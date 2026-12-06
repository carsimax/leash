package uninstall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"syscall"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// maxManagedFileSize is the largest file a cleaner reads.
const maxManagedFileSize = 16 << 20

const managedMarkerPrefix = "<!-- lsh:"

// jsonPath names a member of a JSON document, outermost key first.
type jsonPath []string

// managedHookEvents are the settings hook events lsh installs hooks under.
var managedHookEvents = []string{
	"UserPromptSubmit", "SessionStart", "Stop", "SubagentStop", "PreToolUse", "PostToolUse", "SessionEnd",
}

// managedHookCommands are the hook commands lsh installs or installed. They
// mirror internal/components/agenthooks and must change together with it.
var managedHookCommands = map[string]bool{
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`: true,
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`:                        true,
	"lsh review stop-hook --agent " + string(model.AgentClaudeCode):                                 true,
	"lsh guard pre-tool":  true,
	"lsh guard post-tool": true,
	"lsh guard prompt":    true,
	"lsh session start":   true,
	"lsh session end":     true,
}

// readManagedFile reads a file a cleaner may rewrite. A missing file is
// (nil, nil); a symlink and an oversized file are refused.
func readManagedFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat file %q: %w", path, err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing to read symlink %q", path)
	}
	if info.Size() > maxManagedFileSize {
		return nil, fmt.Errorf("file %q exceeds max managed size %d bytes", path, maxManagedFileSize)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file %q: %w", path, err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", path, err)
	}
	if data == nil {
		data = []byte{}
	}
	return data, nil
}

// --- operations ---

// rewriteFile is an operation that reads path, passes its content through
// edit and stores the outcome. edit returns the new content, whether it
// differs, and whether the file should be deleted instead of written.
func rewriteFile(path, readLabel string, edit func(raw []byte) (updated []byte, changed, remove bool, err error)) operation {
	return operation{typeID: opRewriteFile, path: path, report: true, apply: func(path string) (bool, bool, error) {
		raw, err := readManagedFile(path)
		if err != nil {
			return false, false, fmt.Errorf("%s %q: %w", readLabel, path, err)
		}
		if raw == nil {
			return false, false, nil
		}
		updated, changed, remove, err := edit(raw)
		if err != nil || !changed {
			return false, false, err
		}
		if remove {
			if err := os.Remove(path); err != nil {
				return false, false, fmt.Errorf("remove file %q: %w", path, err)
			}
			return true, true, nil
		}
		if _, err := filemerge.WriteFileAtomic(path, updated, 0o644); err != nil {
			return false, false, err
		}
		return true, false, nil
	}}
}

// rewriteMarkdown removes managed blocks from a prompt file; a file left
// blank is deleted.
func rewriteMarkdown(path string, edit func(content string) (string, bool)) operation {
	return rewriteFile(path, "read file", func(raw []byte) ([]byte, bool, bool, error) {
		updated, changed := edit(string(raw))
		if !changed {
			return nil, false, false, nil
		}
		// Pinned: the section removal keeps carriage returns, so a CRLF file
		// ends with a doubled one on every line.
		updated = restoreLineEndings(raw, updated)
		return []byte(updated), true, strings.TrimSpace(updated) == "", nil
	})
}

// rewriteJSON removes members from a JSON file. With removeEmptied, a
// document left as an empty object is deleted.
func rewriteJSON(path string, removeEmptied bool, paths ...jsonPath) operation {
	return rewriteFile(path, "read json file", func(raw []byte) ([]byte, bool, bool, error) {
		updated, changed, err := removeJSONPaths(raw, paths...)
		if err != nil {
			return nil, false, false, fmt.Errorf("clean json file %q: %w", path, err)
		}
		return updated, changed, removeEmptied && isEmptyJSONObject(updated), nil
	})
}

// rewriteManagedHooks removes the lsh hooks from a settings file.
func rewriteManagedHooks(path string) operation {
	return rewriteFile(path, "read skill-registry hook config", func(raw []byte) ([]byte, bool, bool, error) {
		updated, changed, err := removeManagedHooks(raw)
		if err != nil {
			return nil, false, false, fmt.Errorf("clean skill-registry hook %q: %w", path, err)
		}
		return updated, changed, json.Valid(raw) && isEmptyJSONObject(updated), nil
	})
}

// rewriteStatusLine removes the lsh status line from a settings file. It
// never deletes the file.
func rewriteStatusLine(path string) operation {
	return rewriteFile(path, "read settings", func(raw []byte) ([]byte, bool, bool, error) {
		updated, changed, err := reviewassets.RemoveStatusLineSetting(raw)
		if err != nil {
			return nil, false, false, fmt.Errorf("clean statusLine %q: %w", path, err)
		}
		return updated, changed, false, nil
	})
}

func removeFile(path string) operation {
	return operation{typeID: opRemoveFile, path: path, report: true, apply: func(path string) (bool, bool, error) {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
			return false, false, nil
		}
		if err == nil {
			err = os.Remove(path)
		}
		if err != nil {
			return false, false, fmt.Errorf("remove file %q: %w", path, err)
		}
		return false, true, nil
	}}
}

func removeTree(path string) operation {
	return operation{typeID: opRemoveTree, path: path, report: true, apply: func(path string) (bool, bool, error) {
		_, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return false, false, nil
		}
		if err == nil {
			err = os.RemoveAll(path)
		}
		if err != nil {
			return false, false, fmt.Errorf("remove directory tree %q: %w", path, err)
		}
		return false, true, nil
	}}
}

// removeDirIfEmpty removes path when it is an empty directory. A directory
// that still holds files stays and is reported through the operation notes.
func removeDirIfEmpty(path string) operation {
	return operation{
		typeID: opRemoveDirIfEmpty,
		path:   path,
		report: true,
		notes:  []string{"Remove manually if no longer needed: " + path + " (directory still contains non-managed files)"},
		apply: func(path string) (bool, bool, error) {
			info, err := os.Lstat(path)
			if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.IsDir()) {
				return false, false, nil
			}
			if err == nil {
				err = os.Remove(path)
			}
			switch {
			case err == nil:
				return false, true, nil
			case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTEMPTY), errors.Is(err, syscall.EEXIST):
				return false, false, nil
			default:
				return false, false, fmt.Errorf("remove empty directory %q: %w", path, err)
			}
		},
	}
}

// --- Markdown ---

// removeMarkdownSections removes the managed blocks with the given IDs,
// markers included.
func removeMarkdownSections(content string, ids ...string) (string, bool) {
	updated := content
	for _, id := range ids {
		if !strings.Contains(updated, managedMarkerPrefix+id+" -->") || !strings.Contains(updated, "<!-- /lsh:"+id+" -->") {
			continue
		}
		updated = filemerge.InjectMarkdownSection(updated, id, "")
	}
	return updated, updated != content
}

// removeManagedPersonaPreamble removes the text before the first managed
// marker when it carries the fingerprint of an lsh persona. Without a marker
// nothing is removed: the end of the managed text is unknown.
func removeManagedPersonaPreamble(content string) (string, bool) {
	marker := strings.Index(content, managedMarkerPrefix)
	if marker <= 0 || !isManagedPersona(content[:marker]) {
		return content, false
	}
	return content[marker:], true
}

func isManagedPersona(text string) bool {
	containsAll := func(parts ...string) bool {
		for _, part := range parts {
			if !strings.Contains(text, part) {
				return false
			}
		}
		return true
	}
	return containsAll("## Personality", "Senior Architect", "## Rules") ||
		containsAll("name: lsh Persona", "description: Teaching-oriented persona")
}

func restoreLineEndings(original []byte, updated string) string {
	if !bytes.Contains(original, []byte("\r\n")) {
		return updated
	}
	return strings.ReplaceAll(updated, "\n", "\r\n")
}

// --- JSON ---

// removeJSONPaths removes the given members, and the parent objects that
// removal empties, from a JSON document that may hold comments and trailing
// commas. When something was removed the whole document is re-encoded.
func removeJSONPaths(raw []byte, paths ...jsonPath) ([]byte, bool, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, false, nil
	}
	root, err := unmarshalJSONObject(normalizeJSON(raw))
	if err != nil {
		return nil, false, err
	}
	changed := false
	for _, path := range paths {
		if removeJSONMember(root, path) {
			changed = true
		}
	}
	if !changed {
		return raw, false, nil
	}
	updated, err := encodeJSONLike(raw, root)
	if err != nil {
		return nil, false, err
	}
	return updated, true, nil
}

func removeJSONMember(object map[string]any, path jsonPath) bool {
	if len(path) == 0 {
		return false
	}
	value, present := object[path[0]]
	if !present {
		return false
	}
	if len(path) == 1 {
		delete(object, path[0])
		return true
	}
	child, ok := value.(map[string]any)
	if !ok || !removeJSONMember(child, path[1:]) {
		return false
	}
	if len(child) == 0 {
		delete(object, path[0])
	}
	return true
}

// encodeJSONLike encodes root with sorted keys and two-space indentation,
// using the line ending of the original document.
func encodeJSONLike(original []byte, root map[string]any) ([]byte, error) {
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal json object: %w", err)
	}
	encoded = append(encoded, '\n')
	if bytes.Contains(original, []byte("\r\n")) {
		encoded = bytes.ReplaceAll(encoded, []byte("\n"), []byte("\r\n"))
	}
	return encoded, nil
}

func isEmptyJSONObject(document []byte) bool {
	return string(bytes.TrimSpace(document)) == "{}"
}

// unmarshalJSONObject decodes one JSON object, keeping numbers as written.
func unmarshalJSONObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("unmarshal json object: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unmarshal json object: unexpected trailing JSON payload")
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

// normalizeJSON drops a byte order mark, comments and trailing commas, so
// that a JSONC document parses as JSON. It accepts any input.
func normalizeJSON(raw []byte) []byte {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	return dropTrailingCommas(dropComments(raw))
}

// stringEnd returns the index after the string literal opening at start.
func stringEnd(raw []byte, start int) int {
	for i := start + 1; i < len(raw); i++ {
		switch raw[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(raw)
}

func dropComments(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		switch {
		case raw[i] == '"':
			end := stringEnd(raw, i)
			out = append(out, raw[i:end]...)
			i = end
		case bytes.HasPrefix(raw[i:], []byte("//")):
			for i < len(raw) && raw[i] != '\n' {
				i++
			}
		case bytes.HasPrefix(raw[i:], []byte("/*")):
			end := bytes.Index(raw[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += end + 4
		default:
			out = append(out, raw[i])
			i++
		}
	}
	return out
}

func dropTrailingCommas(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); {
		switch raw[i] {
		case '"':
			end := stringEnd(raw, i)
			out = append(out, raw[i:end]...)
			i = end
			continue
		case ',':
			rest := bytes.TrimLeft(raw[i+1:], " \t\r\n")
			if len(rest) > 0 && (rest[0] == '}' || rest[0] == ']') {
				i++
				continue
			}
		}
		out = append(out, raw[i])
		i++
	}
	return out
}

// --- hooks ---

// removeManagedHooks removes the lsh hook entries from a settings document.
// A plain JSON document is re-encoded; in a document with comments only the
// text of the hooks member changes.
func removeManagedHooks(raw []byte) ([]byte, bool, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, false, nil
	}
	strict := json.Valid(raw)
	var root map[string]any
	var err error
	if strict {
		root, err = unmarshalJSONObject(raw)
	} else {
		root, err = filemerge.UnmarshalJSONObject(raw)
	}
	if err != nil {
		return nil, false, err
	}
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		return raw, false, nil
	}

	var touched []string
	for _, event := range managedHookEvents {
		groups, ok := hooks[event].([]any)
		if !ok {
			continue
		}
		kept, changed := withoutManagedHooks(groups)
		if !changed {
			continue
		}
		touched = append(touched, event)
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
	if len(touched) == 0 {
		return raw, false, nil
	}
	sort.Strings(touched)

	var updated []byte
	switch {
	case strict:
		if len(hooks) == 0 {
			delete(root, "hooks")
		}
		updated, err = encodeJSONLike(raw, root)
	case len(hooks) == 0:
		// Every member of hooks was an emptied event.
		updated, err = cutHookEvents(raw, touched)
	default:
		updated, err = replaceHooksMember(raw, hooks, touched)
	}
	if err != nil {
		return nil, false, err
	}
	return updated, true, nil
}

// withoutManagedHooks drops the managed commands from the groups of one
// event, and every group left without hooks.
func withoutManagedHooks(groups []any) ([]any, bool) {
	kept := make([]any, 0, len(groups))
	changed := false
	for _, group := range groups {
		object, isObject := group.(map[string]any)
		entries, hasHooks := object["hooks"].([]any)
		if !isObject || !hasHooks {
			kept = append(kept, group)
			continue
		}
		remaining := make([]any, 0, len(entries))
		for _, entry := range entries {
			if hook, ok := entry.(map[string]any); ok {
				if command, ok := hook["command"].(string); ok && managedHookCommands[command] {
					continue
				}
			}
			remaining = append(remaining, entry)
		}
		if len(remaining) == 0 {
			changed = true
			continue
		}
		if len(remaining) != len(entries) {
			changed = true
			object["hooks"] = remaining
		}
		kept = append(kept, group)
	}
	return kept, changed
}

func refuseHookRemoval(events []string) error {
	return fmt.Errorf("refuse to remove hooks %v spelled with escapes or holding comments; remove the lsh hooks yourself", events)
}

// cutHookEvents deletes the text of the given events, and of the hooks
// member they leave empty when no comment is attached to it.
func cutHookEvents(raw []byte, events []string) ([]byte, error) {
	updated, kept, err := filemerge.RemoveJSONCMembers(raw, []string{"hooks"}, events, true)
	if err != nil {
		return nil, err
	}
	if len(kept) > 0 {
		return nil, refuseHookRemoval(kept)
	}
	return updated, nil
}

// replaceHooksMember rewrites the text of the hooks member only.
func replaceHooksMember(raw []byte, hooks map[string]any, events []string) ([]byte, error) {
	overlay, err := json.Marshal(map[string]any{"hooks": map[string]any{"__replace__": hooks}})
	if err != nil {
		return nil, err
	}
	updated, err := filemerge.MergeJSONCObjects(raw, overlay)
	if err != nil {
		return nil, refuseHookRemoval(events)
	}
	return updated, nil
}
