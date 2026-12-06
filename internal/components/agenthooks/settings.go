// Package agenthooks keeps the lsh runtime hooks in Claude Code's settings
// file and retires the hooks earlier releases installed there.
package agenthooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Result reports whether a settings file was rewritten and which file the
// call was about.
type Result struct {
	Changed bool
	Files   []string
}

// settingsDocument is a settings file as read from disk.
type settingsDocument struct {
	path    string
	raw     []byte
	missing bool
	// strict is true when raw is blank or plain JSON, so the whole document
	// may be re-encoded; otherwise only the hooks member is replaced.
	strict bool
	root   map[string]any
}

// claudeSettingsPath returns the settings path of a Claude Code adapter, or
// "" when the adapter is another agent or has no settings file.
func claudeSettingsPath(homeDir string, adapter agents.Adapter) string {
	if adapter.Agent() != model.AgentClaudeCode {
		return ""
	}
	return adapter.SettingsPath(homeDir)
}

// loadSettings reads path without following a symlink. The returned error is
// a read error when parseErr is nil; parseErr reports unreadable content.
func loadSettings(path string) (doc settingsDocument, parseErr error, err error) {
	doc.path = path
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		doc.missing = true
	case err != nil:
		return doc, nil, err
	case !info.Mode().IsRegular():
		return doc, nil, fmt.Errorf("hook settings %q is not a regular file", path)
	default:
		if doc.raw, err = os.ReadFile(path); err != nil {
			return doc, nil, err
		}
	}

	switch {
	case len(bytes.TrimSpace(doc.raw)) == 0:
		doc.strict = true
		doc.root = map[string]any{}
	case json.Valid(doc.raw):
		doc.strict = true
		parseErr = json.Unmarshal(doc.raw, &doc.root)
	default:
		doc.root, parseErr = filemerge.UnmarshalJSONObject(doc.raw)
	}
	return doc, parseErr, nil
}

// encode returns the document text with hooks as its hooks member. The
// second error is a refusal of the comment-preserving rewrite.
func (d settingsDocument) encode(hooks map[string]any) (content []byte, rewriteErr error, err error) {
	if d.strict {
		root := d.root
		if root == nil {
			root = map[string]any{}
		}
		root["hooks"] = hooks
		content, err = json.MarshalIndent(root, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		return append(content, '\n'), nil, nil
	}
	overlay, err := json.Marshal(map[string]any{"hooks": map[string]any{"__replace__": hooks}})
	if err != nil {
		return nil, nil, err
	}
	content, rewriteErr = filemerge.MergeJSONCObjects(d.raw, overlay)
	return content, rewriteErr, nil
}

// save writes content to the settings path and reports the outcome.
func (d settingsDocument) save(content []byte) (Result, error) {
	written, err := filemerge.WriteFileAtomic(d.path, content, 0o644)
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: written.Changed, Files: []string{d.path}}, nil
}

// unchanged is the result of a call that had nothing to write.
func (d settingsDocument) unchanged() Result {
	return Result{Files: []string{d.path}}
}

// hooksOf returns the hooks array of a hook group, and false when the value
// is not a group.
func hooksOf(group any) ([]any, bool) {
	object, ok := group.(map[string]any)
	if !ok {
		return nil, false
	}
	hooks, ok := object["hooks"].([]any)
	return hooks, ok
}

// commandOf returns the command of a hook entry, and false when the value is
// not a hook object with a string command.
func commandOf(hook any) (string, bool) {
	object, ok := hook.(map[string]any)
	if !ok {
		return "", false
	}
	command, ok := object["command"].(string)
	return command, ok
}
