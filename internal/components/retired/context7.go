package retired

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// managedContext7Entries are the canonical encodings of the two context7
// server entries lsh wrote.
var managedContext7Entries = map[string]bool{
	`{"args":["-y","@upstash/context7-mcp"],"command":"npx"}`:                                     true,
	`{"args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"],"command":"npx"}`: true,
}

// Context7ConfigPath returns the file that held the context7 server entry.
func Context7ConfigPath(homeDir string) string {
	return filepath.Join(homeDir, ".claude.json")
}

// RemoveContext7 deletes the context7 MCP server entry when it is one lsh
// wrote. It returns the file it rewrote.
func RemoveContext7(homeDir string) ([]string, error) {
	path := Context7ConfigPath(homeDir)
	original, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	root, err := filemerge.UnmarshalJSONObject(original)
	if err != nil {
		return nil, nil
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return nil, nil
	}
	entry, present := servers["context7"]
	if !present || !isManagedContext7(entry) {
		return nil, nil
	}
	delete(servers, "context7")

	content, err := filemerge.MarshalJSONPreservingPermissions(original, root)
	if err != nil {
		return nil, fmt.Errorf("marshal %q after context7 cleanup: %w", path, err)
	}
	if _, err := filemerge.WriteFileAtomicMode(path, append(content, '\n'), 0o600); err != nil {
		return nil, err
	}
	return []string{path}, nil
}

func isManagedContext7(entry any) bool {
	canonical, err := json.Marshal(entry)
	return err == nil && managedContext7Entries[string(canonical)]
}
