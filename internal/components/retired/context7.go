package retired

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// Context7ConfigPath is the file the retired Context7 component registered its
// MCP server in (the user-scope file Claude Code reads MCP servers from).
func Context7ConfigPath(homeDir string) string {
	return filepath.Join(homeDir, ".claude.json")
}

// releasedContext7Entries holds the complete entries leash ever shipped, in
// canonical JSON key order. Extra fields or other pins never match, so an entry
// the user edited stays.
var releasedContext7Entries = []string{
	`{"args":["-y","@upstash/context7-mcp"],"command":"npx"}`,
	`{"args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"],"command":"npx"}`,
}

func isManagedContext7Entry(entry any) bool {
	canonical, err := json.Marshal(entry)
	return err == nil && slices.Contains(releasedContext7Entries, string(canonical))
}

// RemoveContext7 deletes mcpServers.context7 from ~/.claude.json when it is
// exactly an entry leash shipped, leaving every other key in place. It reports
// the file when it rewrote it. A missing or unparsable file, or a user-edited
// entry, is left untouched.
func RemoveContext7(homeDir string) ([]string, error) {
	path := Context7ConfigPath(homeDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	root, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return nil, nil // never touch a file Claude Code owns that we cannot parse
	}
	servers, _ := root["mcpServers"].(map[string]any)
	entry, ok := servers["context7"]
	if !ok || !isManagedContext7Entry(entry) {
		return nil, nil
	}
	delete(servers, "context7")
	encoded, err := filemerge.MarshalJSONPreservingPermissions(raw, root)
	if err != nil {
		return nil, fmt.Errorf("marshal %q after context7 cleanup: %w", path, err)
	}
	if _, err := filemerge.WriteFileAtomicMode(path, append(encoded, '\n'), 0o600); err != nil {
		return nil, err
	}
	return []string{path}, nil
}
