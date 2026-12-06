package claude

import (
	"bytes"
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	// ruleFileMode is the mode of a newly created rule or prompt file; an
	// existing file keeps its own.
	ruleFileMode = 0o644
	// userConfigMode is forced on the user config file on every merge,
	// because it holds the login session.
	userConfigMode = 0o600
	// userConfigMergeAttempts bounds the retries when the user config file
	// changes between the read and the write.
	userConfigMergeAttempts = 4
)

// RuleBody returns content as rule file bytes: the text with one newline
// appended when it does not already end in one.
func RuleBody(content string) []byte {
	body := []byte(content)
	if !bytes.HasSuffix(body, []byte("\n")) {
		body = append(body, '\n')
	}
	return body
}

// WriteRule writes RuleBody(content) to the rule file name and returns the
// write result with the path. The path is returned on failure too.
func WriteRule(homeDir, name, content string) (filemerge.WriteResult, string, error) {
	path := RulePath(homeDir, name)
	result, err := filemerge.WriteFileAtomic(path, RuleBody(content), ruleFileMode)
	return result, path, err
}

// RemoveRule removes the rule file name and then the rules directory when
// that leaves it empty. It reports whether the rule file was removed. A rules
// directory that still holds other files stays, and so does the config root.
func RemoveRule(homeDir, name string) (changed bool, err error) {
	path := RulePath(homeDir, name)
	switch err := os.Remove(path); {
	case err == nil:
		changed = true
	case os.IsNotExist(err):
	default:
		return false, fmt.Errorf("remove rule %q: %w", path, err)
	}
	// A non-recursive remove only succeeds on an empty directory; any other
	// outcome means the directory stays, which is what is wanted.
	_ = os.Remove(RulesDir(homeDir))
	return changed, nil
}

// RemovePromptSections removes the named lsh marker sections from CLAUDE.md
// and reports whether the file changed. A missing file is never created, and
// a file with none of the sections is not rewritten.
func RemovePromptSections(homeDir string, sectionIDs ...string) (changed bool, path string, err error) {
	path = promptFilePath(homeDir)
	original, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, path, nil
		}
		return false, path, fmt.Errorf("read file %q: %w", path, err)
	}

	text := string(original)
	for _, id := range sectionIDs {
		text = filemerge.InjectMarkdownSection(text, id, "")
	}
	if text == string(original) {
		return false, path, nil
	}

	result, err := filemerge.WriteFileAtomic(path, []byte(text), ruleFileMode)
	return result.Changed, path, err
}

// MergeUserConfig merges the JSON object overlayJSON into the user config
// file and leaves that file with mode 0600. The file holds the login session,
// so content that cannot be parsed is refused and never replaced. The path is
// returned in every outcome.
func MergeUserConfig(homeDir string, overlayJSON []byte) (filemerge.WriteResult, string, error) {
	path := UserConfigPath(homeDir)
	for attempt := 0; attempt < userConfigMergeAttempts; attempt++ {
		base, err := readUserConfig(path)
		if err != nil {
			return filemerge.WriteResult{}, path, err
		}
		if _, err := filemerge.UnmarshalJSONObject(base); err != nil {
			return filemerge.WriteResult{}, path, fmt.Errorf(
				"refusing to modify %q: it holds the Claude Code session and could not be parsed as JSON: %w", path, err)
		}
		merged, err := filemerge.MergeJSONObjects(base, overlayJSON)
		if err != nil {
			return filemerge.WriteResult{}, path, err
		}

		// Another process may have written the file since it was read; the
		// merge is only valid for the bytes it was computed from.
		current, err := readUserConfig(path)
		if err != nil {
			return filemerge.WriteResult{}, path, err
		}
		if !bytes.Equal(base, current) {
			continue
		}

		result, err := filemerge.WriteFileAtomicMode(path, merged, userConfigMode)
		if err != nil {
			return filemerge.WriteResult{}, path, err
		}
		return result, path, nil
	}
	return filemerge.WriteResult{}, path, fmt.Errorf(
		"gave up merging into %q after %d attempts: the file kept changing underneath the merge", path, userConfigMergeAttempts)
}

// readUserConfig returns the bytes of the user config file; a missing file
// counts as empty content.
func readUserConfig(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	return content, nil
}
