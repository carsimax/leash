package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const shrinkMinLines = 10

// A rewrite shrinks a document when it keeps fewer than
// shrinkKeepNumerator/shrinkKeepDenominator of its lines.
const shrinkKeepNumerator, shrinkKeepDenominator = 1, 2

// shrinkHeadings are the core headings of a feature document.
var shrinkHeadings = []string{"## Specs", "## Tasks", "## Log"}

// checkDocShrink asks before a write would gut a feature document under
// lsh/tasks or odd/tasks, or drop one of its core headings.
func checkDocShrink(in Input) Decision {
	switch in.ToolName {
	case "Write", "Edit", "MultiEdit":
	default:
		return Decision{}
	}
	path := editedPath(in)
	if path == "" || in.Cwd == "" || !strings.HasSuffix(path, ".md") {
		return Decision{}
	}
	if !inFeatureDocDir(path, in.Cwd) {
		return Decision{}
	}
	abs := g1AbsUnder(path, in.Cwd)
	data, err := os.ReadFile(abs)
	if err != nil {
		return Decision{}
	}
	before := string(data)
	after, ok := textAfterTool(in, before)
	if !ok {
		return Decision{}
	}
	oldLines, newLines := countLines(before), countLines(after)
	var lost []string
	for _, h := range shrinkHeadings {
		if hasHeading(before, h) && !hasHeading(after, h) {
			lost = append(lost, h)
		}
	}
	shrunk := oldLines >= shrinkMinLines && newLines*shrinkKeepDenominator < oldLines*shrinkKeepNumerator
	if !shrunk && len(lost) == 0 {
		return Decision{}
	}
	reason := fmt.Sprintf("lsh safety policy requires confirmation: this %s would rewrite feature document %s (%d lines before, %d lines after)",
		in.ToolName, abs, oldLines, newLines)
	if len(lost) > 0 {
		reason += " and remove the heading " + strings.Join(lost, ", ")
	}
	reason += ". Approve it if the rewrite is intended; otherwise edit only the affected lines."
	return Decision{Action: Ask, Reason: reason}
}

func g1AbsUnder(path, cwd string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	return filepath.Clean(path)
}

// inFeatureDocDir reports whether path sits directly in lsh/tasks or
// odd/tasks under cwd (no subdirectories, no symlink resolution).
func inFeatureDocDir(path, cwd string) bool {
	dir := filepath.Dir(g1AbsUnder(path, cwd))
	return dir == filepath.Join(cwd, "lsh/tasks") || dir == filepath.Join(cwd, "odd/tasks")
}

// textAfterTool computes the file text the tool call would leave behind.
func textAfterTool(in Input, before string) (string, bool) {
	switch in.ToolName {
	case "Write":
		content, ok := in.ToolInput["content"].(string)
		return content, ok
	case "Edit":
		return applyEdit(before, in.ToolInput)
	case "MultiEdit":
		edits, ok := in.ToolInput["edits"].([]any)
		if !ok || len(edits) == 0 {
			return "", false
		}
		text := before
		for _, raw := range edits {
			e, ok := raw.(map[string]any)
			if !ok {
				return "", false
			}
			if text, ok = applyEdit(text, e); !ok {
				return "", false
			}
		}
		return text, true
	}
	return "", false
}

func applyEdit(text string, e map[string]any) (string, bool) {
	oldS, okOld := e["old_string"].(string)
	newS, okNew := e["new_string"].(string)
	if !okOld || !okNew || oldS == "" || !strings.Contains(text, oldS) {
		return "", false
	}
	if all, _ := e["replace_all"].(bool); all {
		return strings.ReplaceAll(text, oldS, newS), true
	}
	return strings.Replace(text, oldS, newS, 1), true
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func hasHeading(text, heading string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimRight(line, " \t\r") == heading {
			return true
		}
	}
	return false
}
