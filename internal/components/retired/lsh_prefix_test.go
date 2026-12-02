package retired

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateLegacyPrefixMovesStateAndRewritesClaudeConfig(t *testing.T) {
	t.Setenv("LSH_HOME", "")
	home := t.TempDir()
	claude := filepath.Join(home, ".claude")
	writeFile(t, filepath.Join(home, ".gentle-ai", "state.json"), `{"agents":["claude-code"]}`)
	writeFile(t, filepath.Join(claude, "CLAUDE.md"), "mine\n<!-- gentle-ai:persona -->\nx\n<!-- /gentle-ai:persona -->\n")
	writeFile(t, filepath.Join(claude, "settings.json"), `{"hooks":{"Stop":[{"hooks":[{"command":"gentle-ai review stop-hook --agent claude-code"}]}],"X":[{"command":"gentle-ai skill-registry refresh --quiet"}]}}`)
	writeFile(t, filepath.Join(claude, "agents", ".gentle-ai-native-agent-ownership.json"), `{"version":1,"files":{"jd-judge-a.md":"aa","review-risk.md":"bb"}}`)
	writeFile(t, filepath.Join(claude, "agents", "jd-judge-a.md"), "old")
	writeFile(t, filepath.Join(home, ".gentle-ai", "backups", "1", "manifest.json"), `{"root_dir": "`+filepath.Join(home, ".gentle-ai", "backups", "1")+`"}`)
	writeFile(t, filepath.Join(claude, "agents", "mine.md"), "user agent")
	writeFile(t, filepath.Join(claude, "skills", "judgment-day", "SKILL.md"), "old")

	changed, err := MigrateLegacyPrefix(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("migration reported no changes")
	}

	if _, err := os.Stat(filepath.Join(home, ".lsh", "state.json")); err != nil {
		t.Fatalf("state was not moved: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".gentle-ai")); !os.IsNotExist(err) {
		t.Fatalf("legacy state folder still exists: %v", err)
	}
	md, _ := os.ReadFile(filepath.Join(claude, "CLAUDE.md"))
	if want := "mine\n<!-- lsh:persona -->\nx\n<!-- /lsh:persona -->\n"; string(md) != want {
		t.Fatalf("CLAUDE.md = %q, want %q", md, want)
	}
	settings, _ := os.ReadFile(filepath.Join(claude, "settings.json"))
	if strings.Contains(string(settings), "gentle-ai") || !strings.Contains(string(settings), `"lsh review stop-hook --agent claude-code"`) || !strings.Contains(string(settings), `"lsh skill-registry refresh --quiet"`) {
		t.Fatalf("settings.json hooks not rewritten: %s", settings)
	}
	ledger, err := os.ReadFile(filepath.Join(claude, "agents", ".lsh-native-agent-ownership.json"))
	if err != nil || strings.Contains(string(ledger), "jd-") || !strings.Contains(string(ledger), "review-risk.md") {
		t.Fatalf("ownership ledger = %s, %v; want renamed without jd- entries", ledger, err)
	}
	manifest, _ := os.ReadFile(filepath.Join(home, ".lsh", "backups", "1", "manifest.json"))
	if want := `{"root_dir": "` + filepath.Join(home, ".lsh", "backups", "1") + `"}`; string(manifest) != want {
		t.Fatalf("backup manifest = %s, want %s", manifest, want)
	}
	for _, gone := range []string{"agents/jd-judge-a.md", "skills/judgment-day"} {
		if _, err := os.Lstat(filepath.Join(claude, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(claude, "agents", "mine.md")); err != nil {
		t.Fatalf("user agent was touched: %v", err)
	}

	again, err := MigrateLegacyPrefix(home)
	if err != nil || len(again) != 0 {
		t.Fatalf("second run = %v, %v; want a no-op", again, err)
	}
}

func TestMigrateLegacyPrefixLeavesExistingLshStateAlone(t *testing.T) {
	t.Setenv("LSH_HOME", "")
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".gentle-ai", "state.json"), "old")
	writeFile(t, filepath.Join(home, ".lsh", "state.json"), "new")
	writeFile(t, filepath.Join(home, ".claude", "CLAUDE.md"), "<!-- gentle-ai:persona -->")

	changed, err := MigrateLegacyPrefix(home)
	if err != nil || len(changed) != 0 {
		t.Fatalf("migration = %v, %v; want a no-op", changed, err)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".lsh", "state.json")); string(data) != "new" {
		t.Fatalf("lsh state overwritten: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md")); string(data) != "<!-- gentle-ai:persona -->" {
		t.Fatalf("CLAUDE.md touched: %q", data)
	}
}
