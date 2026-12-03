package guard

import (
	"fmt"
	"strings"
	"testing"
)

// probeDoc builds a 30-line feature document with the three tracked headings.
func probeDoc() string {
	lines := []string{"# feat", "## Specs"}
	for i := 0; i < 12; i++ {
		lines = append(lines, fmt.Sprintf("- spec %d", i))
	}
	lines = append(lines, "## Tasks")
	for i := 0; i < 8; i++ {
		lines = append(lines, fmt.Sprintf("- task %d", i))
	}
	lines = append(lines, "## Log")
	for len(lines) < 30 {
		lines = append(lines, fmt.Sprintf("- log %d", len(lines)))
	}
	return strings.Join(lines, "\n") + "\n"
}

func probeContent(n int) string {
	lines := []string{"## Specs", "## Tasks", "## Log"}
	for len(lines) < n {
		lines = append(lines, "- keep")
	}
	return strings.Join(lines, "\n") + "\n"
}

func probeInput(tool, cwd, path string, ti map[string]any) Input {
	in := shrinkInput(tool, cwd, path, ti)
	in.AgentID = "agent-1" // subagent: full-delegation deny does not interfere
	return in
}

// Break: moving the 50% boundary or miscounting lines (15 of 30 is kept, 14 is not).
func TestShrinkProbeBoundary(t *testing.T) {
	cwd := shrinkFixture(t, "lsh/tasks/x.md", probeDoc())
	if d := Evaluate(probeInput("Write", cwd, "lsh/tasks/x.md", map[string]any{"content": probeContent(15)})); d.Action != Allow {
		t.Fatalf("15 of 30 lines: got %+v, want Allow", d)
	}
	d := Evaluate(probeInput("Write", cwd, "lsh/tasks/x.md", map[string]any{"content": probeContent(14)}))
	if d.Action != Ask || !strings.Contains(d.Reason, "(30 lines before, 14 lines after)") {
		t.Fatalf("14 of 30 lines: got %+v, want Ask with counts", d)
	}
}

// Break: resolving a relative path against the process cwd instead of Input.Cwd.
func TestShrinkProbeRelativePath(t *testing.T) {
	cwd := shrinkFixture(t, "lsh/tasks/x.md", probeDoc())
	if d := Evaluate(probeInput("Write", cwd, "lsh/tasks/x.md", map[string]any{"content": "# gone\n"})); d.Action != Ask {
		t.Fatalf("got %+v, want Ask", d)
	}
}

// Break: matching nested directories under lsh/tasks.
func TestShrinkProbeSubdirectoryIsOutOfScope(t *testing.T) {
	cwd := shrinkFixture(t, "lsh/tasks/sub/y.md", probeDoc())
	if d := Evaluate(probeInput("Write", cwd, "lsh/tasks/sub/y.md", map[string]any{"content": "# gone\n"})); d.Action != Allow {
		t.Fatalf("got %+v, want Allow", d)
	}
}

// Break: an Edit that renames a heading not counted as losing it.
func TestShrinkProbeEditRenamesHeading(t *testing.T) {
	cwd := shrinkFixture(t, "lsh/tasks/x.md", probeDoc())
	d := Evaluate(probeInput("Edit", cwd, "lsh/tasks/x.md", map[string]any{"old_string": "## Log\n", "new_string": "## History\n"}))
	if d.Action != Ask || !strings.Contains(d.Reason, "remove the heading ## Log") {
		t.Fatalf("got %+v, want Ask naming the lost ## Log heading", d)
	}
}
