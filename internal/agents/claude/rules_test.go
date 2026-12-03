package claude

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRulePathsLiveUnderClaudeRulesDir(t *testing.T) {
	home := t.TempDir()
	if got, want := RulesDir(home), filepath.Join(home, ".claude", "rules"); got != want {
		t.Fatalf("RulesDir() = %q, want %q", got, want)
	}
	if got, want := NewAdapter().RulesDir(home), RulesDir(home); got != want {
		t.Fatalf("Adapter.RulesDir() = %q, want %q", got, want)
	}
	if got, want := RulePath(home, RuleEngram), filepath.Join(home, ".claude", "rules", "lsh-engram.md"); got != want {
		t.Fatalf("RulePath() = %q, want %q", got, want)
	}
}

func TestWriteRuleIsByteIdenticalToMarkerBodyAndIdempotent(t *testing.T) {
	home := t.TempDir()
	first, path, err := WriteRule(home, RuleEngram, "body line")
	if err != nil || !first.Changed {
		t.Fatalf("first WriteRule() = %+v, %v", first, err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "body line\n" {
		t.Fatalf("rule bytes = %q", got)
	}
	second, _, err := WriteRule(home, RuleEngram, "body line")
	if err != nil || second.Changed {
		t.Fatalf("second WriteRule() = %+v, %v; want no change", second, err)
	}
}

func TestRemovePromptSectionsPreservesUserContent(t *testing.T) {
	home := t.TempDir()
	path := (&Adapter{}).SystemPromptFile(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := "# Mine\n\nkeep me\n\n<!-- lsh:persona -->\nP\n<!-- /lsh:persona -->\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, _, err := RemovePromptSections(home, "persona", "engram-protocol")
	if err != nil || !changed {
		t.Fatalf("RemovePromptSections() = %v, %v", changed, err)
	}
	got, _ := os.ReadFile(path)
	want := "# Mine\n\nkeep me\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"
	if string(got) != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	changed, _, err = RemovePromptSections(home, "persona", "engram-protocol")
	if err != nil || changed {
		t.Fatalf("second RemovePromptSections() = %v, %v; want no-op", changed, err)
	}
}

func TestRemovePromptSectionsNeverCreatesMissingFile(t *testing.T) {
	home := t.TempDir()
	changed, path, err := RemovePromptSections(home, "persona")
	if err != nil || changed {
		t.Fatalf("RemovePromptSections() = %v, %v", changed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md must not be created, stat err = %v", err)
	}
}

func TestRemoveRuleKeepsDirWithUserRules(t *testing.T) {
	home := t.TempDir()
	if _, _, err := WriteRule(home, RuleCommits, "x"); err != nil {
		t.Fatal(err)
	}
	user := filepath.Join(RulesDir(home), "mine.md")
	if err := os.WriteFile(user, []byte("u"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := RemoveRule(home, RuleCommits)
	if err != nil || !changed {
		t.Fatalf("RemoveRule() = %v, %v", changed, err)
	}
	if _, err := os.Stat(user); err != nil {
		t.Fatalf("user rule must survive: %v", err)
	}
	// Remove the user rule; a second RemoveRule is a no-op that drops the empty dir.
	_ = os.Remove(user)
	if changed, err := RemoveRule(home, RuleCommits); err != nil || changed {
		t.Fatalf("second RemoveRule() = %v, %v", changed, err)
	}
	if _, err := os.Stat(RulesDir(home)); !os.IsNotExist(err) {
		t.Fatalf("empty rules dir should be removed, stat err = %v", err)
	}
}
