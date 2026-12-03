package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxOpenFeatures      = 5
	maxFeatureDocBytes   = 256 << 10
	maxFeatureLineRunes  = 200
	openFeaturesHeader   = "Open ODD features in this project (resume with mem_search on `lsh/<feature>/tasks`, then read the document):"
	featureTasksHeading  = "## Tasks"
	featureStatusKeyword = "status:"
)

// openFeature is one feature document with at least one unfinished task, described by its first one.
type openFeature struct {
	Path, Name, TaskID, Links, Status string
}

var taskLinksRE = regexp.MustCompile(`^\[[^\]]*\]`)

// parseOpenFeature scans the `## Tasks` list of a feature document; ok is false when no task line is open.
func parseOpenFeature(path, doc string) (openFeature, bool) {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "# ") {
			name = strings.TrimSpace(line[2:])
			break
		}
	}
	inTasks := false
	for _, line := range strings.Split(doc, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "## ") {
			inTasks = strings.TrimSpace(line) == featureTasksHeading
			continue
		}
		if !inTasks || !strings.HasPrefix(line, "- ") {
			continue
		}
		rest := strings.TrimSpace(line[2:])
		i := strings.Index(rest, featureStatusKeyword)
		if i < 0 {
			continue
		}
		status := strings.TrimSpace(rest[i+len(featureStatusKeyword):])
		if j := strings.Index(status, " — "); j >= 0 {
			status = strings.TrimSpace(status[:j])
		}
		lower := strings.ToLower(status)
		if status == "" || strings.HasPrefix(lower, "done") || strings.HasPrefix(lower, "dropped") {
			continue
		}
		id, after, _ := strings.Cut(rest, " ")
		return openFeature{Path: path, Name: name, TaskID: id, Links: taskLinksRE.FindString(strings.TrimSpace(after)), Status: status}, true
	}
	return openFeature{}, false
}

// openFeaturesContext lists the open features of <cwd>/lsh/tasks/*.md; "" when there is nothing to say. Read-only and never fails.
func openFeaturesContext(cwd string) string {
	if cwd == "" {
		return ""
	}
	entries, err := os.ReadDir(filepath.Join(cwd, "lsh", "tasks"))
	if err != nil {
		return ""
	}
	var lines []string
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		full := filepath.Join(cwd, "lsh", "tasks", e.Name())
		if info, err := os.Stat(full); err != nil || info.Size() > maxFeatureDocBytes {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		f, ok := parseOpenFeature("lsh/tasks/"+e.Name(), string(data))
		if !ok {
			continue
		}
		next := strings.TrimSpace(f.TaskID + " " + f.Links)
		lines = append(lines, truncateRunes(fmt.Sprintf("- `%s` %s — next: %s — status: %s", f.Path, f.Name, next, f.Status), maxFeatureLineRunes))
	}
	if len(lines) == 0 {
		return ""
	}
	omitted := 0
	if len(lines) > maxOpenFeatures {
		omitted = len(lines) - maxOpenFeatures
		lines = lines[:maxOpenFeatures]
	}
	out := openFeaturesHeader + "\n" + strings.Join(lines, "\n")
	if omitted > 0 {
		out += fmt.Sprintf("\n(%d more open features omitted)", omitted)
	}
	return out
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
