package engram

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
)

func TestInjectClaudeMigratesProtocolBlockOutOfClaudeMD(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := "# mine\n\nuser text\n\n<!-- lsh:engram-protocol -->\nold\n<!-- /lsh:engram-protocol -->\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"
	if err := os.WriteFile(promptPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil || !result.Changed {
		t.Fatalf("Inject() = %+v, %v", result, err)
	}
	got, _ := os.ReadFile(promptPath)
	if want := "# mine\n\nuser text\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"; string(got) != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	if !containsPath(result.Files, claude.RulePath(home, claude.RuleEngram)) {
		t.Fatalf("Files %v missing rule path", result.Files)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil || second.Changed {
		t.Fatalf("second Inject() = %+v, %v; want no-op", second, err)
	}
}

func TestInjectClaudeRuleIsByteIdenticalToMarkerBodyAndHonoursSlimFull(t *testing.T) {
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	for _, tc := range []struct {
		name, version, want string
	}{
		{"full", "1.3.9", protocolFull()},
		{"slim", aboveFloorVersion, protocolSlim()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if _, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{Version: tc.version}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(claude.RulePath(home, claude.RuleEngram))
			if err != nil {
				t.Fatal(err)
			}
			want := tc.want
			if !strings.HasSuffix(want, "\n") {
				want += "\n"
			}
			if string(got) != want {
				t.Fatalf("rule differs from protocol text (%d vs %d bytes)", len(got), len(want))
			}
		})
	}
}

func TestInjectWorkspaceKeepsProtocolMarkerBlock(t *testing.T) {
	ws := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	if _, err := InjectWorkspaceWithOptions(ws, claudeAdapter(), InjectOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(ws, ".claude", "CLAUDE.md"))
	if err != nil || !strings.Contains(string(got), "<!-- lsh:engram-protocol -->") {
		t.Fatalf("workspace scope must keep the marker block, err=%v", err)
	}
	if _, err := os.Stat(claude.RulePath(ws, claude.RuleEngram)); !os.IsNotExist(err) {
		t.Fatalf("workspace scope must not write a rule file, stat err = %v", err)
	}
}

func containsPath(files []string, want string) bool {
	for _, f := range files {
		if f == want {
			return true
		}
	}
	return false
}
