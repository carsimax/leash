package persona

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestGentlemanInstallWritesOnlyNeutralStyle(t *testing.T) {
	home := t.TempDir()
	if _, err := Inject(home, claudeAdapter(), model.PersonaGentleman); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	styles := filepath.Join(home, ".claude", "output-styles")
	if _, err := os.Stat(filepath.Join(styles, "neutral.md")); err != nil {
		t.Fatalf("neutral.md missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(styles, "gentleman.md")); !os.IsNotExist(err) {
		t.Fatalf("gentleman.md must not be written, stat err=%v", err)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil || !strings.Contains(string(raw), `"outputStyle": "Neutral"`) {
		t.Fatalf("settings outputStyle not Neutral: %q err=%v", raw, err)
	}
}

func TestLegacyGentlemanStyleCleanup(t *testing.T) {
	for _, p := range []model.PersonaID{model.PersonaGentleman, model.PersonaNeutral} {
		t.Run(string(p)+"/managed removed", func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "output-styles", "gentleman.md")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, legacyManagedStyleFixture(t), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Inject(home, claudeAdapter(), p); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("managed gentleman.md should be removed, stat err=%v", err)
			}
		})
		t.Run(string(p)+"/user-modified kept", func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "output-styles", "gentleman.md")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("my own style"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Inject(home, claudeAdapter(), p); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "my own style" {
				t.Fatalf("user gentleman.md changed: %q err=%v", got, err)
			}
		})
	}
}

func TestLegacyOutputStyleGentlemanBecomesNeutralPreservingOtherKeys(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	original := "{\n  // keep me\n  \"permissions\": {\"allow\": [\"Read\"]},\n  \"outputStyle\": \"Gentleman\",\n  \"mine\": 1\n}\n"
	if err := os.WriteFile(settings, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, claudeAdapter(), model.PersonaGentleman); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	raw, _ := os.ReadFile(settings)
	got := string(raw)
	if strings.Contains(got, "Gentleman") || !strings.Contains(got, `"outputStyle": "Neutral"`) {
		t.Fatalf("outputStyle not migrated:\n%s", got)
	}
	for _, keep := range []string{"// keep me", `"permissions": {"allow": ["Read"]}`, `"mine": 1`} {
		if !strings.Contains(got, keep) {
			t.Fatalf("lost %q:\n%s", keep, got)
		}
	}
}

// legacyManagedStyleFixture is a formerly shipped gentleman.md (its hash is in
// filemerge.legacyGentlemanStyleDigests).
func legacyManagedStyleFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "legacy-gentleman-style.md"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
