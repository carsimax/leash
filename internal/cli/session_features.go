package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	openFeaturesHeader   = "Open ODD features in this project (resume with mem_search on `lsh/<feature>/tasks`, then read the document):"
	openFeatureDocLimit  = 256 << 10
	openFeatureLineLimit = 200
	openFeaturesShown    = 5
)

// openFeature is a feature document with at least one unfinished task.
type openFeature struct {
	Path, Name, TaskID, Links, Status string
}

// openFeaturesContext lists the open feature documents of cwd/lsh/tasks. It
// is read-only and returns "" when there is nothing to list.
func openFeaturesContext(cwd string) string {
	if cwd == "" {
		return ""
	}
	dir := filepath.Join(cwd, "lsh", "tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var lines []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > openFeatureDocLimit {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		if feature, ok := parseOpenFeature("lsh/tasks/"+entry.Name(), string(data)); ok {
			lines = append(lines, feature.line())
		}
	}
	if len(lines) == 0 {
		return ""
	}
	out := append([]string{openFeaturesHeader}, lines[:min(len(lines), openFeaturesShown)]...)
	if extra := len(lines) - openFeaturesShown; extra > 0 {
		out = append(out, fmt.Sprintf("(%d more open features omitted)", extra))
	}
	return strings.Join(out, "\n")
}

func (f openFeature) line() string {
	next := strings.TrimSpace(f.TaskID + " " + f.Links)
	line := "- `" + f.Path + "` " + f.Name + " — next: " + next + " — status: " + f.Status
	if runes := []rune(line); len(runes) > openFeatureLineLimit {
		line = string(runes[:openFeatureLineLimit-1]) + "…"
	}
	return line
}

// parseOpenFeature describes doc by its first unfinished task, or reports
// false when every task is finished.
func parseOpenFeature(path, doc string) (openFeature, bool) {
	inTasks := false
	for _, line := range strings.Split(doc, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimRight(line, " \t") == "## Tasks" {
			inTasks = true
			continue
		}
		if strings.HasPrefix(line, "## ") {
			inTasks = false
			continue
		}
		if !inTasks || !strings.HasPrefix(line, "- ") {
			continue
		}
		_, after, found := strings.Cut(line, "status:")
		if !found {
			continue
		}
		status, _, _ := strings.Cut(after, " — ")
		status = strings.TrimSpace(status)
		if taskFinished(status) {
			continue
		}
		name := firstHeading(doc)
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		id, links := taskIDAndLinks(line[2:])
		return openFeature{Path: path, Name: name, TaskID: id, Links: links, Status: status}, true
	}
	return openFeature{}, false
}

// firstHeading returns the trimmed text of the first "# " line of doc.
func firstHeading(doc string) string {
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	return ""
}

func taskFinished(status string) bool {
	lower := strings.ToLower(status)
	return status == "" || strings.HasPrefix(lower, "done") || strings.HasPrefix(lower, "dropped")
}

// taskIDAndLinks splits a task line after "- " into its ID (the first word)
// and the "[…]" group directly following it, if any.
func taskIDAndLinks(task string) (id, links string) {
	id, rest, _ := strings.Cut(task, " ")
	rest = strings.TrimLeft(rest, " ")
	if strings.HasPrefix(rest, "[") {
		if end := strings.Index(rest, "]"); end >= 0 {
			links = rest[:end+1]
		}
	}
	return id, links
}
