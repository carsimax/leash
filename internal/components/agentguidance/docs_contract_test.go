package agentguidance_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The user guides describe the same workflow the installed prompt states.
// These checks tie them together through identifiers, not sentences: a heading
// the guides quote must be one the prompt names, and the links between the two
// guides must resolve.

var guideFiles = []string{"usage.md", "trigger-rules.md"}

func readGuide(t *testing.T, name string) string {
	t.Helper()
	return mustReadFile(t, filepath.Join("..", "..", "..", "docs", name))
}

func TestGuidesQuoteOnlyHeadingsThePromptNames(t *testing.T) {
	_, files := installGlobalClaude(t)
	var prompt strings.Builder
	for _, path := range sortedKeys(files) {
		prompt.WriteString(files[path])
	}
	quoted := 0
	for _, name := range guideFiles {
		for heading := range tickedExamples(map[string]string{name: readGuide(t, name)}, "## ") {
			quoted++
			if !strings.Contains(prompt.String(), "`"+heading+"`") {
				t.Errorf("docs/%s quotes the heading `%s`, which no installed rule or skill names", name, heading)
			}
		}
	}
	if quoted < 4 {
		t.Errorf("the guides quote %d headings; the feature document and edit-surfaces headings are expected", quoted)
	}
}

var (
	guideLink    = regexp.MustCompile(`\]\(((?:usage|trigger-rules)\.md)?#([a-z0-9-]+)\)`)
	guideHeading = regexp.MustCompile(`(?m)^#{1,6} +(.+?) *$`)
	slugDropped  = regexp.MustCompile("[^a-z0-9 -]")
)

func headingSlugs(content string) map[string]bool {
	slugs := map[string]bool{}
	for _, match := range guideHeading.FindAllStringSubmatch(content, -1) {
		slug := slugDropped.ReplaceAllString(strings.ToLower(match[1]), "")
		slugs[strings.ReplaceAll(slug, " ", "-")] = true
	}
	return slugs
}

func TestGuideSectionLinksResolve(t *testing.T) {
	slugs := map[string]map[string]bool{}
	for _, name := range guideFiles {
		slugs[name] = headingSlugs(readGuide(t, name))
	}
	links := 0
	for _, name := range guideFiles {
		for _, match := range guideLink.FindAllStringSubmatch(readGuide(t, name), -1) {
			target := match[1]
			if target == "" {
				target = name
			}
			links++
			if !slugs[target][match[2]] {
				t.Errorf("docs/%s links to %s#%s, which is no heading there", name, target, match[2])
			}
		}
	}
	if links == 0 {
		t.Error("found no section link between the guides; the extraction is stale")
	}
}
