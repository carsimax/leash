package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveRuleKeepsUserRuleAndDir(t *testing.T) {
	home := t.TempDir()
	mine := filepath.Join(RulesDir(home), "my-rule.md")
	if err := os.MkdirAll(RulesDir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(RulePath(home, RuleEngram), []byte("e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("mine\x00\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	changed, err := RemoveRule(home, RuleEngram)
	if err != nil || !changed {
		t.Fatalf("RemoveRule() = %v, %v; want true, nil", changed, err)
	}
	if got, err := os.ReadFile(mine); err != nil || string(got) != "mine\x00\n" {
		t.Fatalf("user rule altered: %q, %v", got, err)
	}
	if _, err := os.Stat(RulesDir(home)); err != nil {
		t.Fatalf("rules dir must remain: %v", err)
	}
	if changed, err := RemoveRule(home, RuleEngram); err != nil || changed {
		t.Fatalf("second RemoveRule() = %v, %v; want false, nil", changed, err)
	}
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRule(home, RuleCodeGraph); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(RulesDir(home)); !os.IsNotExist(err) {
		t.Fatalf("empty rules dir must be removed, err=%v", err)
	}
}

func TestRemovePromptSectionsKeepsUserText(t *testing.T) {
	home := t.TempDir()
	path := (&Adapter{}).SystemPromptFile(home)

	if changed, _, err := RemovePromptSections(home, "persona", "engram-protocol"); err != nil || changed {
		t.Fatalf("missing CLAUDE.md: changed=%v err=%v", changed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md must not be created, err=%v", err)
	}

	seed := "# U\nA\n\n<!-- lsh:persona -->\nP\n<!-- /lsh:persona -->\nB\n<!-- lsh:engram-protocol -->\nE\n<!-- /lsh:engram-protocol -->\n\nC\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, _, err := RemovePromptSections(home, "persona", "engram-protocol")
	if err != nil || !changed {
		t.Fatalf("RemovePromptSections() = %v, %v", changed, err)
	}
	got, _ := os.ReadFile(path)
	text := string(got)
	if strings.Contains(text, "lsh:") {
		t.Fatalf("marker left behind: %q", text)
	}
	ia, ib, ic := strings.Index(text, "A"), strings.Index(text, "B"), strings.Index(text, "C")
	if ia < 0 || ib < ia || ic < ib {
		t.Fatalf("user text lost or reordered: %q", text)
	}
	changed, _, err = RemovePromptSections(home, "persona", "engram-protocol")
	again, _ := os.ReadFile(path)
	if err != nil || changed || string(again) != text {
		t.Fatalf("second call: changed=%v err=%v identical=%v", changed, err, string(again) == text)
	}
}
