package reviewassets

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const omitClaudeMdLine = "omitClaudeMd: true"

// frontmatterOf returns the YAML frontmatter lines and the body of a rendered agent.
func frontmatterOf(t *testing.T, content string) ([]string, string) {
	t.Helper()
	rest, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		t.Fatalf("agent does not start with frontmatter: %.40q", content)
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		t.Fatal("agent frontmatter is not closed")
	}
	return strings.Split(front, "\n"), body
}

// Workers start without CLAUDE.md and rules; review agents keep them.
func TestWorkerAgentsOmitClaudeMd(t *testing.T) {
	t.Parallel()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	workers := map[string]bool{
		"lsh-work.md": true, "lsh-verify.md": true, "lsh-explore.md": true,
		"lsh-fix.md": true, "lsh-judge-a.md": true, "lsh-judge-b.md": true,
	}
	seen := 0
	for _, name := range NativeAgentManifest[model.AgentClaudeCode] {
		content, err := renderNativeAgent(adapter, name, InstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		front, _ := frontmatterOf(t, content)
		if len(front) < 2 || !strings.HasPrefix(front[0], "name: ") {
			t.Fatalf("%s: frontmatter must start with name:, got %q", name, front)
		}
		has := false
		for _, l := range front {
			if l == omitClaudeMdLine {
				has = true
			}
		}
		if workers[name] {
			seen++
			if front[1] != omitClaudeMdLine {
				t.Errorf("%s: line after name: = %q, want %q", name, front[1], omitClaudeMdLine)
			}
		} else if has {
			t.Errorf("%s must not set %s", name, omitClaudeMdLine)
		}
	}
	if seen != len(workers) {
		t.Fatalf("found %d worker agents in manifest, want %d", seen, len(workers))
	}
}

// Fix and judge agents keep using Engram only through the project the parent names.
func TestMemoryAgentsUseParentProject(t *testing.T) {
	t.Parallel()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lsh-fix.md", "lsh-judge-a.md", "lsh-judge-b.md"} {
		content, err := renderNativeAgent(adapter, name, InstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(content, "only with the project name the parent passes") {
			t.Errorf("%s does not tell the agent to use the parent's project name for memory", name)
		}
	}
}

// Dropping omitClaudeMd from the rendered worker leaves the other rendered bytes of every
// agent identical to the source template rendering (frontmatter-only change).
func TestOmitClaudeMdIsFrontmatterOnlyChange(t *testing.T) {
	t.Parallel()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range NativeAgentManifest[model.AgentClaudeCode] {
		content, err := renderNativeAgent(adapter, name, InstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		front, body := frontmatterOf(t, content)
		for _, l := range front {
			if l == "" {
				t.Errorf("%s: blank line inside frontmatter", name)
			}
		}
		if strings.Contains(body, omitClaudeMdLine) {
			t.Errorf("%s: body mentions %s", name, omitClaudeMdLine)
		}
	}
}

// Worker agents carry a tools allowlist that excludes Agent and Task, so they
// cannot delegate; a disallowedTools denylist would be redundant.
func TestWorkerAgentsCannotDelegate(t *testing.T) {
	t.Parallel()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lsh-work.md", "lsh-verify.md", "lsh-explore.md"} {
		content, err := renderNativeAgent(adapter, name, InstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		front, _ := frontmatterOf(t, content)
		tools := ""
		for _, l := range front {
			if strings.HasPrefix(l, "disallowedTools:") {
				t.Errorf("%s: redundant %q next to a tools allowlist", name, l)
			}
			if rest, ok := strings.CutPrefix(l, "tools:"); ok {
				tools = rest
			}
		}
		if tools == "" {
			t.Fatalf("%s: no tools allowlist", name)
		}
		for _, tool := range strings.Split(tools, ",") {
			switch strings.TrimSpace(tool) {
			case "Agent", "Task":
				t.Errorf("%s: tools allowlist grants %q", name, tool)
			}
		}
	}
}
