package catalog

import (
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestMVPComponentsExactContentAndOrder(t *testing.T) {
	want := []Component{
		{ID: "engram", Name: "Engram", Description: "Persistent cross-session memory"},
		{ID: "skills", Name: "Skills", Description: "Curated coding skill library"},
		{ID: "persona", Name: "Persona", Description: "Managed agent behavior and conversation tone"},
		{ID: "permissions", Name: "Permissions", Description: "Security-first defaults and guardrails"},
	}
	if got := MVPComponents(); !reflect.DeepEqual(got, want) {
		t.Fatalf("MVPComponents() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestMVPSkillsExactContentAndOrder(t *testing.T) {
	want := []struct{ id, category string }{
		{"sdd-init", "sdd"},
		{"sdd-apply", "sdd"},
		{"sdd-verify", "sdd"},
		{"sdd-explore", "sdd"},
		{"sdd-research", "sdd"},
		{"sdd-propose", "sdd"},
		{"sdd-spec", "sdd"},
		{"sdd-design", "sdd"},
		{"sdd-tasks", "sdd"},
		{"sdd-archive", "sdd"},
		{"sdd-onboard", "sdd"},
		{"go-testing", "testing"},
		{"lsh-bench", "testing"},
		{"skill-creator", "workflow"},
		{"skill-improver", "workflow"},
		{"lsh-debugging", "workflow"},
		{"lsh-diagnose", "workflow"},
		{"lsh-judgment", "workflow"},
		{"skill-registry", "workflow"},
		{"chained-pr", "workflow"},
		{"cognitive-doc-design", "workflow"},
		{"work-unit-commits", "workflow"},
		{"lsh-review-defect-workflow", "workflow"},
		{"tui-design", "workflow"},
	}
	got := MVPSkills()
	if len(got) != len(want) {
		t.Fatalf("MVPSkills() has %d entries, want %d", len(got), len(want))
	}
	for i, w := range want {
		expected := Skill{ID: model.SkillID(w.id), Name: w.id, Category: w.category, Priority: "p0"}
		if got[i] != expected {
			t.Errorf("MVPSkills()[%d] = %+v, want %+v", i, got[i], expected)
		}
	}
}

func TestAccessorsReturnIndependentCopies(t *testing.T) {
	t.Run("agents", func(t *testing.T) {
		want := AllAgents()
		first := AllAgents()
		first[0] = Agent{ID: "corrupted"}
		_ = append(first[:0], Agent{ID: "appended"})
		if got := AllAgents(); !reflect.DeepEqual(got, want) {
			t.Fatalf("AllAgents() after mutating an earlier result = %+v", got)
		}
		if !IsSupportedAgent(model.AgentClaudeCode) || IsSupportedAgent("corrupted") {
			t.Fatal("IsSupportedAgent followed a caller's mutation")
		}
	})
	t.Run("components", func(t *testing.T) {
		want := MVPComponents()
		first := MVPComponents()
		first[0], first[3] = first[3], Component{}
		if got := MVPComponents(); !reflect.DeepEqual(got, want) {
			t.Fatalf("MVPComponents() after mutating an earlier result = %+v", got)
		}
	})
	t.Run("skills", func(t *testing.T) {
		want := MVPSkills()
		first := MVPSkills()
		for i := range first {
			first[i] = Skill{}
		}
		if got := MVPSkills(); !reflect.DeepEqual(got, want) {
			t.Fatalf("MVPSkills() after mutating an earlier result = %+v", got)
		}
	})
}

func TestIsSupportedAgentIsExact(t *testing.T) {
	for _, agent := range AllAgents() {
		if !IsSupportedAgent(agent.ID) {
			t.Errorf("IsSupportedAgent(%q) = false for a catalog entry", agent.ID)
		}
	}
	for _, id := range []model.AgentID{
		"", "Claude-Code", "CLAUDE-CODE", " claude-code", "claude-code ", "claude-code\n",
		"claude", "claude-code-2", "Claude Code", "codex", "opencode", "pi", "gemini",
	} {
		if IsSupportedAgent(id) {
			t.Errorf("IsSupportedAgent(%q) = true, want false", id)
		}
	}
}

func TestCatalogAccessorsDoNotAllocateBeyondTheReturnedSlice(t *testing.T) {
	if n := testing.AllocsPerRun(100, func() { _ = IsSupportedAgent("claude-code") }); n != 0 {
		t.Errorf("IsSupportedAgent allocates %v times, want 0", n)
	}
	for name, call := range map[string]func(){
		"AllAgents":     func() { sinkLen = len(AllAgents()) },
		"MVPComponents": func() { sinkLen = len(MVPComponents()) },
		"MVPSkills":     func() { sinkLen = len(MVPSkills()) },
	} {
		if n := testing.AllocsPerRun(100, call); n > 1 {
			t.Errorf("%s allocates %v times, want at most 1", name, n)
		}
	}
}

// sinkLen keeps the accessor calls above from being optimized away.
var sinkLen int
