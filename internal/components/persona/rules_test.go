package persona

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const commitsLine = "- Write commit messages in the conventional commits format, and leave out \"Co-Authored-By\" trailers and any other AI attribution, so the history shows only the user as author.\n"

func TestInjectClaudeGlobalRetiresPersonaBlockAndKeepsCommitsRule(t *testing.T) {
	home := t.TempDir()
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := "mine\n\n<!-- lsh:persona -->\n## Rules\nold\n<!-- /lsh:persona -->\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"
	if err := os.WriteFile(promptPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Inject(home, claudeAdapter(), model.PersonaNeutral)
	if err != nil || !result.Changed {
		t.Fatalf("Inject() = %+v, %v", result, err)
	}
	got, _ := os.ReadFile(promptPath)
	if want := "mine\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"; string(got) != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	rule, err := os.ReadFile(claude.RulePath(home, claude.RuleCommits))
	if err != nil || string(rule) != commitsLine {
		t.Fatalf("lsh-commits.md = %q, %v", rule, err)
	}
	style, err := os.ReadFile(filepath.Join(home, ".claude", "output-styles", "neutral.md"))
	if err != nil || string(style) != assets.MustRead("claude/output-style-neutral.md") {
		t.Fatalf("output style must be installed unchanged, err=%v", err)
	}
	settings, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if !strings.Contains(string(settings), `"outputStyle"`) {
		t.Fatalf("outputStyle setting missing: %s", settings)
	}

	second, err := Inject(home, claudeAdapter(), model.PersonaNeutral)
	if err != nil || second.Changed {
		t.Fatalf("second Inject() = %+v, %v; want no-op", second, err)
	}
}

func TestInjectClaudeGlobalNeverCreatesClaudeMD(t *testing.T) {
	home := t.TempDir()
	if _, err := Inject(home, claudeAdapter(), model.PersonaNeutral); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md must not be created, stat err = %v", err)
	}
}

func TestInjectWorkspaceKeepsResidualBlock(t *testing.T) {
	ws := t.TempDir()
	if _, err := InjectWorkspace(ws, claudeAdapter(), model.PersonaNeutral); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(ws, ".claude", "CLAUDE.md"))
	if err != nil || !strings.Contains(string(got), "<!-- lsh:persona -->") {
		t.Fatalf("workspace scope must keep the persona block, err=%v", err)
	}
	if _, err := os.Stat(claude.RulePath(ws, claude.RuleCommits)); !os.IsNotExist(err) {
		t.Fatalf("workspace scope must not write a rule file, stat err = %v", err)
	}
}
