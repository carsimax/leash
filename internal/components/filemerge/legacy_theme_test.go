package filemerge

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// managedGentlemanTheme is the exact content the retired installer wrote.
const managedGentlemanTheme = "{\n  \"name\": \"gentleman\",\n  \"base\": \"dark\",\n  \"overrides\": {\n    \"briefLabelYou\": \"#DCA561\",\n    \"chromeYellow\": \"#DCA561\",\n    \"diffAdded\": \"#3F4A2D\",\n    \"diffAddedWord\": \"#76946A\",\n    \"diffRemoved\": \"#5C3838\",\n    \"diffRemovedWord\": \"#C34043\",\n    \"rainbow_yellow\": \"#DCA561\",\n    \"yellow_FOR_SUBAGENTS_ONLY\": \"#DCA561\"\n  }\n}\n"

func writeLegacy(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readLegacy(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRemoveLegacyClaudeThemeRemovesOnlyManagedKeyAndFiles(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	themes := filepath.Join(dir, "themes")
	writeLegacy(t, settings, "{\n  // mine\n  \"model\": \"x\",\n  \"theme\": \"gentleman\",\n  \"hooks\": {\"Stop\": []}\n}\n")
	writeLegacy(t, filepath.Join(themes, "gentleman.json"), managedGentlemanTheme)
	writeLegacy(t, filepath.Join(themes, "gentleman-cute.json"), "user edited")

	changed, err := RemoveLegacyClaudeTheme(settings, themes)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{settings, filepath.Join(themes, "gentleman.json")}; !reflect.DeepEqual(changed, want) {
		t.Fatalf("changed = %v, want %v", changed, want)
	}
	if got, want := readLegacy(t, settings), "{\n  // mine\n  \"model\": \"x\",\n  \"hooks\": {\"Stop\": []}\n}\n"; got != want {
		t.Fatalf("settings = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(themes, "gentleman.json")); !os.IsNotExist(err) {
		t.Fatalf("managed theme file should be gone: %v", err)
	}
	if readLegacy(t, filepath.Join(themes, "gentleman-cute.json")) != "user edited" {
		t.Fatal("non-matching theme file must be kept")
	}
}

func TestRemoveLegacyClaudeThemeKeepsOtherThemeValuesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	original := "{\"theme\":\"dark\"}\n"
	writeLegacy(t, settings, original)
	for i := 0; i < 2; i++ {
		changed, err := RemoveLegacyClaudeTheme(settings, filepath.Join(dir, "themes"))
		if err != nil || len(changed) != 0 {
			t.Fatalf("changed=%v err=%v", changed, err)
		}
	}
	if readLegacy(t, settings) != original {
		t.Fatal("user theme must stay byte-for-byte")
	}
	// Missing files are not an error.
	if _, err := RemoveLegacyClaudeTheme(filepath.Join(dir, "none.json"), filepath.Join(dir, "none")); err != nil {
		t.Fatal(err)
	}
}
