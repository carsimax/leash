package communitytool

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// codeGraphStrategy says how CodeGraph reaches an agent.
type codeGraphStrategy string

const (
	// codeGraphNative: `codegraph install --target` knows the agent.
	codeGraphNative codeGraphStrategy = "native"
	// codeGraphExcluded: the agent gets no CodeGraph integration.
	codeGraphExcluded codeGraphStrategy = "excluded"
)

// codeGraphCompatibility is what lsh knows about CodeGraph for one agent.
type codeGraphCompatibility struct {
	Agent    model.AgentID
	Strategy codeGraphStrategy
	// Target is the agent's name for `codegraph install --target`.
	Target string
	// OwnedPaths lists the files the upstream installer may write.
	OwnedPaths func(homeDir string, adapter agents.Adapter) []string
	// Postcondition reports the file that proves the agent is wired.
	Postcondition func(homeDir string, adapter agents.Adapter) (string, bool)
}

// codeGraphCompatibilityTable has one entry per supported agent.
var codeGraphCompatibilityTable = map[model.AgentID]codeGraphCompatibility{
	model.AgentClaudeCode: {
		Agent:         model.AgentClaudeCode,
		Strategy:      codeGraphNative,
		Target:        "claude",
		OwnedPaths:    codeGraphOwnedPaths,
		Postcondition: hasCodeGraphToolWiring,
	},
}

func codeGraphOwnedPaths(homeDir string, adapter agents.Adapter) []string {
	paths := codeGraphToolWiringPaths(homeDir, adapter)
	if adapter.SupportsSystemPrompt() {
		paths = append(paths, adapter.SystemPromptFile(homeDir))
	}
	return paths
}

// compatibleAgents keeps the agents the table gives a CodeGraph strategy.
func compatibleAgents(reg *agents.Registry, found []agents.InstalledAgent) []agents.Adapter {
	var adapters []agents.Adapter
	for _, agent := range found {
		entry, known := codeGraphCompatibilityTable[agent.ID]
		if !known || entry.Strategy == codeGraphExcluded {
			continue
		}
		if adapter, ok := reg.Get(agent.ID); ok {
			adapters = append(adapters, adapter)
		}
	}
	return adapters
}

func selectedCompatibleAgents(reg *agents.Registry, homeDir string) []agents.Adapter {
	return compatibleAgents(reg, agents.DiscoverSelected(reg, homeDir))
}

// --- wiring ---

// codeGraphToolWiringPaths returns the files in which the agent records its
// CodeGraph MCP server.
func codeGraphToolWiringPaths(homeDir string, adapter agents.Adapter) []string {
	if adapter.Agent() == model.AgentClaudeCode {
		return []string{claude.UserConfigPath(homeDir)}
	}
	var paths []string
	for _, path := range []string{adapter.MCPConfigPath(homeDir, codeGraphCommand), adapter.SettingsPath(homeDir)} {
		if strings.TrimSpace(path) != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// pinnedCodeGraphPathDetector is an optional adapter capability.
type pinnedCodeGraphPathDetector interface {
	PinnedCodeGraphPath(homeDir string) (string, bool)
}

// hasCodeGraphToolWiring reports whether the agent is wired to CodeGraph and
// names the file that proves it.
func hasCodeGraphToolWiring(homeDir string, adapter agents.Adapter) (string, bool) {
	if adapter.Agent() == model.AgentClaudeCode {
		path := claude.UserConfigPath(homeDir)
		if claudeConfigWiresCodeGraph(path) {
			return path, true
		}
		return "", false
	}
	if detector, ok := adapter.(agents.EffectiveCodeGraphWiringDetector); ok {
		if path, configured := detector.EffectiveCodeGraphWiring(homeDir); configured {
			return path, true
		}
		if pinned, ok := adapter.(pinnedCodeGraphPathDetector); ok {
			return pinned.PinnedCodeGraphPath(homeDir)
		}
		return "", false
	}
	for _, path := range codeGraphToolWiringPaths(homeDir, adapter) {
		if fileMentionsCodeGraph(path) {
			return path, true
		}
	}
	return "", false
}

// claudeConfigWiresCodeGraph requires strict JSON with
// mcpServers.codegraph.command set to exactly "codegraph".
func claudeConfigWiresCodeGraph(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(data, &config) != nil {
		return false
	}
	var server struct {
		Command any `json:"command"`
	}
	if json.Unmarshal(config.MCPServers[codeGraphCommand], &server) != nil {
		return false
	}
	return server.Command == codeGraphCommand
}

func fileMentionsCodeGraph(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(strings.ToLower(string(data)), codeGraphCommand)
}

// --- rollback ---

// codeGraphSnapshot is the state of one path before the install ran.
type codeGraphSnapshot struct {
	path    string
	existed bool
	data    []byte
	mode    fs.FileMode
}

// snapshotCodeGraphPaths records each path as absent or as a regular file
// with its bytes and mode. Directories are not recorded.
func snapshotCodeGraphPaths(paths []string) ([]codeGraphSnapshot, error) {
	var snapshots []codeGraphSnapshot
	for _, path := range paths {
		snapshot, keep, err := snapshotCodeGraphPath(path)
		if err != nil {
			return snapshots, fmt.Errorf("snapshot CodeGraph path %q: %w", path, err)
		}
		if keep {
			snapshots = append(snapshots, snapshot)
		}
	}
	return snapshots, nil
}

func snapshotCodeGraphPath(path string) (codeGraphSnapshot, bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return codeGraphSnapshot{path: path}, true, nil
	}
	if err != nil {
		return codeGraphSnapshot{}, false, err
	}
	if info.IsDir() {
		return codeGraphSnapshot{}, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return codeGraphSnapshot{}, false, err
	}
	return codeGraphSnapshot{path: path, existed: true, data: data, mode: info.Mode().Perm()}, true, nil
}

// restoreCodeGraphPaths puts every snapshotted path back. It tries all of
// them and can be repeated.
func restoreCodeGraphPaths(snapshots []codeGraphSnapshot) error {
	var failures []error
	for _, snapshot := range snapshots {
		if err := restoreCodeGraphPath(snapshot); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func restoreCodeGraphPath(snapshot codeGraphSnapshot) error {
	if !snapshot.existed {
		if err := os.Remove(snapshot.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove candidate-created CodeGraph file %q: %w", snapshot.path, err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(snapshot.path), 0o755); err != nil {
		return fmt.Errorf("restore CodeGraph file %q: %w", snapshot.path, err)
	}
	if err := os.WriteFile(snapshot.path, snapshot.data, snapshot.mode); err != nil {
		return fmt.Errorf("restore CodeGraph file %q: %w", snapshot.path, err)
	}
	if err := os.Chmod(snapshot.path, snapshot.mode); err != nil {
		return fmt.Errorf("restore CodeGraph file %q: %w", snapshot.path, err)
	}
	return nil
}
