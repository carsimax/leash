package permissions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const commentedSettings = `// Personal settings.
{
  "zeta": 1, // keep last-ish
  /* model pick */
  "model": "opus",
  "alpha": true,
}
`

func TestInjectPreservesJSONCCommentsAndKeyOrder(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(commentedSettings), 0o644); err != nil {
		t.Fatal(err)
	}

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !first.Changed || len(first.Warnings) != 0 {
		t.Fatalf("Inject() = %+v, want changed without warnings", first)
	}
	got, _ := os.ReadFile(path)
	text := string(got)
	for _, want := range []string{"// Personal settings.", "// keep last-ish", "/* model pick */", `"auto"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("settings lost %q:\n%s", want, text)
		}
	}
	if !(strings.Index(text, `"zeta"`) < strings.Index(text, `"model"`) && strings.Index(text, `"model"`) < strings.Index(text, `"alpha"`)) {
		t.Fatalf("key order changed:\n%s", text)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("second Inject() error = %v", err)
	}
	if second.Changed {
		t.Fatalf("second Inject() changed = true")
	}
	again, _ := os.ReadFile(path)
	if string(again) != text {
		t.Fatalf("second merge not byte-identical:\n%s\n---\n%s", text, again)
	}
}

func TestInjectFallsBackWithWarningWhenJSONCRefused(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	// A comment nested inside the touched "permissions" value is refused.
	base := "{\n  \"permissions\": {\n    // mine\n    \"allow\": [\"Bash(ls)\"]\n  }\n}\n"
	if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "comments in "+path+" could not be preserved") {
		t.Fatalf("Warnings = %q, want one comments-not-preserved warning", result.Warnings)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), `"auto"`) || !strings.Contains(string(got), `Bash(ls)`) {
		t.Fatalf("fallback merge lost content:\n%s", got)
	}
}

func TestInjectJSONCUpgradesLegacyModeKeepingCommentsAndKeepsHandSetMode(t *testing.T) {
	for _, tt := range []struct {
		name, mode, want string
	}{
		{"legacy", "bypassPermissions", `"defaultMode": "auto"`},
		{"hand-set", "acceptEdits", `"defaultMode": "acceptEdits"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			base := "// mine\n{\n  \"zeta\": 1, // keep\n  \"permissions\": {\"defaultMode\": \"" + tt.mode + "\", \"deny\": []}\n}\n"
			if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := Inject(home, claudeAdapter())
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Warnings) != 0 {
				t.Fatalf("unexpected warnings: %q", result.Warnings)
			}
			got, _ := os.ReadFile(path)
			text := string(got)
			for _, want := range []string{"// mine", "// keep", `"zeta": 1`, tt.want} {
				if !strings.Contains(text, want) {
					t.Fatalf("settings missing %q:\n%s", want, text)
				}
			}
			second, err := Inject(home, claudeAdapter())
			if err != nil {
				t.Fatal(err)
			}
			if again, _ := os.ReadFile(path); second.Changed || string(again) != text {
				t.Fatalf("second injection not a no-op:\n%s", again)
			}
		})
	}
}
