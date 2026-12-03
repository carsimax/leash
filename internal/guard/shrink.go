package guard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// shrinkMinLines is the smallest document the line-ratio rule applies to.
	shrinkMinLines = 10
	// A result keeping fewer than 1/2 of the lines (after*2 < before) is a shrink.
	shrinkKeepNumerator, shrinkKeepDenominator = 1, 2
)

var shrinkHeadings = []string{"## Specs", "## Tasks", "## Log"}

// checkDocShrink asks for confirmation when a write would leave an existing
// feature document (`<cwd>/lsh/tasks/*.md` or `<cwd>/odd/tasks/*.md`) almost
// empty or without one of its core headings. It is stateless per call and
// fails open: a new, unreadable or unparsable target gives no opinion.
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
	if !filepath.IsAbs(path) {
		path = filepath.Join(in.Cwd, path)
	}
	path = filepath.Clean(path)
	if !inFeatureDocDir(path, in.Cwd) {
		return Decision{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Decision{}
	}
	before := string(raw)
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
		in.ToolName, path, oldLines, newLines)
	if len(lost) > 0 {
		reason += " and remove the heading " + strings.Join(lost, ", ")
	}
	return Decision{Action: Ask, Reason: reason + ". Approve it if the rewrite is intended; otherwise edit only the affected lines."}
}

// inFeatureDocDir reports whether path sits directly in <cwd>/lsh/tasks or
// <cwd>/odd/tasks, the same directory test as fullDelegationAllowed.
func inFeatureDocDir(path, cwd string) bool {
	for _, dir := range []string{"lsh/tasks", "odd/tasks"} {
		if filepath.Dir(path) == filepath.Join(cwd, dir) {
			return true
		}
	}
	return false
}

// textAfterTool returns the file text the tool call would leave, or false
// when the input cannot be applied (missing fields, old_string not found).
func textAfterTool(in Input, before string) (string, bool) {
	switch in.ToolName {
	case "Write":
		content, ok := in.ToolInput["content"].(string)
		return content, ok
	case "Edit":
		return applyEdit(before, in.ToolInput)
	}
	edits, ok := in.ToolInput["edits"].([]any)
	if !ok || len(edits) == 0 {
		return "", false
	}
	text := before
	for _, e := range edits {
		m, ok := e.(map[string]any)
		if !ok {
			return "", false
		}
		if text, ok = applyEdit(text, m); !ok {
			return "", false
		}
	}
	return text, true
}

func applyEdit(text string, e map[string]any) (string, bool) {
	oldS, ok1 := e["old_string"].(string)
	newS, ok2 := e["new_string"].(string)
	if !ok1 || !ok2 || oldS == "" || !strings.Contains(text, oldS) {
		return "", false
	}
	if all, _ := e["replace_all"].(bool); all {
		return strings.ReplaceAll(text, oldS, newS), true
	}
	return strings.Replace(text, oldS, newS, 1), true
}

// countLines counts text lines; a final newline does not start another line.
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
