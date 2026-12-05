package agentguidance_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

// Some strings in the prompt are matched by code: the guard parses the Risk
// line, the Spec reference and the edit-surfaces section of a launch prompt,
// and the writer agent looks for fixed headings. These tests take the examples
// the installed text itself gives and run them through that code, so the text
// cannot teach a form the code rejects.

var tickedSpan = regexp.MustCompile("`([^`\n]+)`")

// tickedExamples returns every backticked span of the installed rules and
// skills that starts with prefix, with the files that carry it.
func tickedExamples(files map[string]string, prefix string) map[string][]string {
	examples := map[string][]string{}
	for _, path := range sortedKeys(files) {
		for _, match := range tickedSpan.FindAllStringSubmatch(files[path], -1) {
			if strings.HasPrefix(match[1], prefix) && !slices.Contains(examples[match[1]], path) {
				examples[match[1]] = append(examples[match[1]], path)
			}
		}
	}
	return examples
}

func inARule(paths []string) bool {
	return slices.ContainsFunc(paths, func(path string) bool { return strings.HasPrefix(path, "rules/") })
}

func TestRiskLineExamplesParseWithTheGuard(t *testing.T) {
	_, files := installGlobalClaude(t)
	var item, none bool
	for example, paths := range tickedExamples(files, "Risk:") {
		if !strings.Contains(example, "item") {
			if n, found := guard.DeclaredHighRiskItem(example); found {
				t.Errorf("%v: `%s` declares high-risk item %d to the guard", paths, example, n)
			}
			none = none || inARule(paths)
			continue
		}
		item = item || inARule(paths)
		for n := 1; n <= 6; n++ {
			line := strings.Replace(example, "item N", "item "+strconv.Itoa(n), 1)
			if got, found := guard.DeclaredHighRiskItem("Change summary.\n" + line + "\n"); !found || got != n {
				t.Errorf("%v: `%s` with N=%d parses as (%d, %v)", paths, example, n, got, found)
			}
		}
	}
	if !item || !none {
		t.Errorf("the rules must show a Risk line that names an item and one that names none (item=%v, none=%v)", item, none)
	}
}

func TestSpecReferenceExamplesNameAFeatureDocumentToTheGuard(t *testing.T) {
	_, files := installGlobalClaude(t)
	examples := tickedExamples(files, "Spec:")
	var inRule bool
	for example, paths := range examples {
		inRule = inRule || inARule(paths)
		root := t.TempDir()
		line := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(example, "demo")
		document := regexp.MustCompile(`\S+/tasks/\S+\.md`).FindString(line)
		if document == "" {
			t.Errorf("%v: `%s` names no tasks document", paths, example)
			continue
		}
		if guard.NamesExistingFeatureDocumentTask(line, root) {
			t.Errorf("%v: `%s` is accepted before its document exists", paths, example)
		}
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(document)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, document), []byte("# demo\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if !guard.NamesExistingFeatureDocumentTask("Verify the unit.\n"+line+"\n", root) {
			t.Errorf("%v: `%s` does not name a task of an existing feature document to the guard", paths, example)
		}
	}
	if !inRule {
		t.Error("no rule shows a Spec reference example")
	}
}

const surfacesHeading = "## Allowed edit surfaces"

// The surfaces example is the rule line that shows the heading together with
// entries: every backticked span on it that is shaped like a path is an entry,
// and a span that is itself a heading must close the section.
func TestAllowedEditSurfacesExampleParsesWithTheGuard(t *testing.T) {
	_, files := installGlobalClaude(t)
	examples := 0
	for _, name := range []string{"lsh-orchestrator.md", "lsh-odd.md"} {
		for _, line := range strings.Split(files[rulePath(name)], "\n") {
			var entries, closing []string
			heading := false
			for _, match := range tickedSpan.FindAllStringSubmatch(line, -1) {
				switch {
				case match[1] == surfacesHeading:
					heading = true
				case strings.HasPrefix(match[1], "## "):
					closing = append(closing, match[1])
				case strings.ContainsAny(match[1], "/.") && !strings.Contains(match[1], " "):
					entries = append(entries, match[1])
				}
			}
			if !heading || len(entries) == 0 {
				continue
			}
			examples++
			prompt := "Do the unit.\n\n" + surfacesHeading + "\n" + strings.Join(entries, "\n") + "\n"
			for _, next := range closing {
				prompt += "\n" + next + "\nfree text that is no path\n"
			}
			paths, problem := guard.ParseAllowedEditSurfaces(prompt)
			slices.Sort(entries)
			slices.Sort(paths)
			if problem != "" || !slices.Equal(paths, entries) {
				t.Errorf("rule %s example %v parses as %v, problem %q", name, entries, paths, problem)
			}
		}
	}
	if examples != 1 {
		t.Errorf("the rules show %d edit-surfaces examples with entries, want exactly 1", examples)
	}
}

// Every heading the writer agent looks for in its task message is named, in
// backticks, by the text that tells the parent how to write that message.
func TestWriterAgentHeadingsAreNamedToTheParent(t *testing.T) {
	_, files := installGlobalClaude(t)
	agent, err := assets.Read("claude/agents/lsh-work.md")
	if err != nil {
		t.Fatal(err)
	}
	parent := files[rulePath("lsh-orchestrator.md")] + files[rulePath("lsh-odd.md")] + files[skillPath("lsh-writer-handoff")]
	headings := tickedExamples(map[string]string{"lsh-work.md": agent}, "## ")
	if len(headings) < 4 || headings[surfacesHeading] == nil {
		t.Fatalf("lsh-work names headings %v; the extraction is stale", headings)
	}
	for heading := range headings {
		if !strings.Contains(parent, "`"+heading+"`") {
			t.Errorf("lsh-work reads `%s`, which neither rule nor the writer handoff skill names", heading)
		}
	}
}
