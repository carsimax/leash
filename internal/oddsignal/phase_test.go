package oddsignal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInferPhase(t *testing.T) {
	in := func(k, v string) map[string]any { return map[string]any{k: v} }
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		want       string
	}{
		{"read", "Read", nil, "exploring"},
		{"codegraph", "mcp__codegraph__codegraph_explore", nil, "exploring"},
		{"web", "WebSearch", nil, "exploring"},
		{"question", "AskUserQuestion", nil, "deciding"},
		{"todo", "TodoWrite", nil, "planning"},
		{"edit", "Edit", in("file_path", "/a/b.go"), "implementing"},
		{"edit task doc", "Write", in("file_path", "/r/lsh/tasks/x.md"), "planning"},
		{"explore agent", "Agent", in("subagent_type", "lsh-explore"), "exploring"},
		{"work agent", "Task", in("subagent_type", "lsh-work"), "implementing"},
		{"fix agent", "Agent", in("subagent_type", "lsh-fix"), "implementing"},
		{"verify agent", "Agent", in("subagent_type", "lsh-verify"), "checking"},
		{"unknown agent", "Agent", in("subagent_type", "other"), ""},
		{"go test", "Bash", in("command", "cd x && go test ./..."), "checking"},
		{"env npm test", "Bash", in("command", "CI=1 npm run test"), "checking"},
		{"git status", "Bash", in("command", "git status"), "exploring"},
		{"git commit ambiguous", "Bash", in("command", "git commit -m x"), ""},
		{"unknown tool", "Mystery", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := InferPhase(c.tool, c.input); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestPostToolRecordsPhaseOnlyForPrimarySession(t *testing.T) {
	st := State{Phase: "exploring"}
	PostTool(Input{SessionID: "s", ToolName: "Edit", ToolInput: map[string]any{"file_path": "/a"}, AgentID: "sub"}, &st, Deps{})
	if st.Phase != "exploring" {
		t.Fatalf("subagent changed phase: %q", st.Phase)
	}
	PostTool(Input{SessionID: "s", ToolName: "Edit", ToolInput: map[string]any{"file_path": "/a"}}, &st, Deps{})
	PostTool(Input{SessionID: "s", ToolName: "Mystery"}, &st, Deps{})
	if st.Phase != "implementing" {
		t.Fatalf("phase %q", st.Phase)
	}
}

func TestStorePhaseRoundTripAndOldState(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := s.Save("a", State{Lookups: 2, Phase: "checking"}); err != nil {
		t.Fatal(err)
	}
	if got := s.Load("a"); got.Phase != "checking" || got.Lookups != 2 {
		t.Fatalf("%+v", got)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "old.json"), []byte(`{"lookups":3,"bytes":9,"explore_notified":true,"backstop_notified":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Load("old"); got.Phase != "" || got.Lookups != 3 || !got.ExploreNotified {
		t.Fatalf("%+v", got)
	}
}
