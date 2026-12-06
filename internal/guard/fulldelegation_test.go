package guard

import (
	"strings"
	"testing"
)

func fdInput(tool, key, path string) Input {
	return Input{ToolName: tool, ToolInput: map[string]any{key: path}, Cwd: "/work/proj", Home: "/home/u", FullDelegation: true}
}

func TestFullDelegationEdits(t *testing.T) {
	deny := []Input{
		fdInput("Edit", "file_path", "/work/proj/main.go"),
		fdInput("Write", "file_path", "README.md"),
		fdInput("MultiEdit", "file_path", "/work/proj/internal/x.go"),
		fdInput("NotebookEdit", "notebook_path", "/work/proj/n.ipynb"),
		fdInput("Write", "file_path", "/work/proj/lsh/tasks/../secret.md"),
		fdInput("Write", "file_path", "lsh/tasks/../../x.md"),
		fdInput("Write", "file_path", "/work/proj/lsh/tasks/sub/x.md"),
		fdInput("Write", "file_path", "/work/proj/lsh/tasks/x.go"),
		fdInput("Write", "file_path", "/home/u/.claude/projects/p/x.md"),
		fdInput("Write", "file_path", "/home/u/.claude/projects/p/notmemory/x.md"),
		fdInput("Write", "file_path", "/home/u/.claude/projects/p/memory"),
	}
	for _, in := range deny {
		d := Evaluate(in)
		if d.Action != Deny || !strings.Contains(d.Reason, "Full-delegation mode is on: the parent session does not edit repository files") || !strings.Contains(d.Reason, "lsh-work") || strings.Contains(d.Reason, "lsh orchestrator mode") || !strings.Contains(d.Reason, "Only the user can change the orchestrator mode") {
			t.Errorf("%v: got %+v", in.ToolInput, d)
		}
	}
	allow := []Input{
		fdInput("Write", "file_path", "/work/proj/lsh/tasks/feat.md"),
		fdInput("Edit", "file_path", "odd/tasks/feat.md"),
		fdInput("Write", "file_path", "/home/u/.claude/projects/-work-proj/memory/note.md"),
		fdInput("Write", "file_path", "/home/u/.claude/plans/plan.md"),
		fdInput("Bash", "command", "touch x"),
		fdInput("Read", "file_path", "/work/proj/main.go"),
	}
	sub := fdInput("Edit", "file_path", "/work/proj/main.go")
	sub.AgentID = "a1"
	organic := fdInput("Edit", "file_path", "/work/proj/main.go")
	organic.FullDelegation = false
	allow = append(allow, sub, organic)
	for _, in := range allow {
		if d := Evaluate(in); d.Action == Deny {
			t.Errorf("%s %v: denied: %s", in.ToolName, in.ToolInput, d.Reason)
		}
	}
}

func TestFullDelegationKeepsSensitiveAsk(t *testing.T) {
	in := fdInput("Write", "file_path", "/work/proj/lsh/tasks/.env")
	in.AgentID = "a1"
	if d := Evaluate(in); d.Action != Ask || !strings.Contains(d.Reason, "sensitive path") {
		t.Fatalf("got %+v", d)
	}
}
