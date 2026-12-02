package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/versions"
)

type InjectionResult struct {
	Changed bool
	Files   []string
}

// Inject registers the Context7 MCP server for the adapter. targetDir is the
// scoped injection root (the home directory for user scope, the workspace for
// workspace scope). Claude Code user-scope registration goes to ~/.claude.json,
// the only user-scope file Claude Code reads MCP servers from (issue #1868);
// workspace scope writes project-scoped servers to <project-root>/.mcp.json,
// the file Claude Code loads project MCP servers from (issue #2213).
func Inject(homeDir, targetDir string, adapter agents.Adapter) (InjectionResult, error) {
	if !adapter.SupportsMCP() {
		return InjectionResult{}, nil
	}

	if adapter.MCPStrategy() == model.StrategySeparateMCPFiles && adapter.Agent() == model.AgentClaudeCode {
		if targetDir == homeDir {
			return injectClaudeUserConfig(homeDir, adapter)
		}
		return injectClaudeWorkspaceMCPJSON(targetDir, adapter)
	}
	return InjectionResult{}, fmt.Errorf("mcp injector does not support MCP strategy %d for agent %q", adapter.MCPStrategy(), adapter.Agent())
}

// context7Args returns the pinned args slice for the Context7 MCP server.
func context7Args() []string {
	return []string{"-y", "--package=@upstash/context7-mcp@" + versions.Context7MCP, "--", "context7-mcp"}
}

func mergeSettingsJSON(path string, baseJSON, overlay []byte) ([]byte, error) {
	return filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
}

// injectClaudeUserConfig registers Context7 in ~/.claude.json, the only
// user-scope location Claude Code reads MCP servers from — settings.json
// silently ignores the top-level mcpServers key earlier versions wrote
// (issue #1868).
func injectClaudeUserConfig(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	overlay := []byte(`{"mcpServers":{"context7":{"__replace__":` + string(DefaultContext7ServerJSON()) + `}}}`)
	writeResult, configPath, err := claude.MergeUserMCPServer(homeDir, "context7", overlay, isManagedContext7Entry)
	if err != nil {
		return InjectionResult{}, err
	}

	return InjectionResult{Changed: writeResult.Changed, Files: []string{configPath}}, nil
}

// injectClaudeWorkspaceMCPJSON registers Context7 in <project-root>/.mcp.json,
// the file Claude Code loads project-scoped MCP servers from. The merge
// preserves unrelated servers and any other top-level config the user authored,
// and a backup is already snapshotted by the installer before this step runs.
func injectClaudeWorkspaceMCPJSON(workspaceDir string, adapter agents.Adapter) (InjectionResult, error) {
	mcpPath := filepath.Join(workspaceDir, ".mcp.json")
	mcpWrite, err := mergeJSONFile(mcpPath, DefaultContext7OverlayJSON())
	if err != nil {
		return InjectionResult{}, fmt.Errorf("merge context7 into %q: %w", mcpPath, err)
	}

	return InjectionResult{Changed: mcpWrite.Changed, Files: []string{mcpPath}}, nil
}

// releasedContext7ManagedDefaults contains complete persisted entries in canonical
// JSON key order, not overlay directives. Extra fields or different pins never match.
var releasedContext7ManagedDefaults = []string{
	`{"args":["-y","@upstash/context7-mcp"],"command":"npx"}`,                                     // v1.0.0: mcp/context7.go
	`{"args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"],"command":"npx"}`, // v1.30.0: mcp/context7.go + versions.Context7MCP
}

func isManagedContext7Entry(entry any) bool {
	canonical, err := json.Marshal(entry)
	return err == nil && slices.Contains(releasedContext7ManagedDefaults, string(canonical))
}

func mergeJSONFile(path string, overlay []byte) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	merged, err := mergeContext7JSON(path, baseJSON, overlay)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
}

func context7Entry(root map[string]any, keys ...string) (any, bool) {
	for _, key := range keys {
		root, _ = root[key].(map[string]any)
	}
	entry, exists := root["context7"]
	return entry, exists
}

func mergeContext7JSON(path string, base, overlay []byte) ([]byte, error) {
	// Keep the existing JSONC refusal checks even when no write is needed.
	merged, err := mergeSettingsJSON(path, base, overlay)
	if err != nil {
		return nil, err
	}
	root, err := filemerge.UnmarshalJSONObject(base)
	defaults, _ := filemerge.UnmarshalJSONObject(overlay)
	if err == nil {
		for _, keys := range [][]string{{"mcpServers"}, {"servers"}, {"mcp"}, {"mcp", "servers"}} {
			if target, installs := context7Entry(defaults, keys...); installs {
				if entry, exists := context7Entry(root, keys...); exists {
					if !isManagedContext7Entry(entry) {
						return base, nil
					}
					// Replace the whole recognized default, never retaining legacy keys.
					server := target.(map[string]any)
					if _, replaces := server["__replace__"]; !replaces {
						replacement := maps.Clone(server)
						clear(server)
						server["__replace__"] = replacement
						overlay, err = json.Marshal(defaults)
						if err != nil {
							return nil, err
						}
						return mergeSettingsJSON(path, base, overlay)
					}
				}
			}
		}
	}
	return merged, nil
}

var osReadFile = func(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read json file %q: %w", path, err)
	}

	return content, nil
}
