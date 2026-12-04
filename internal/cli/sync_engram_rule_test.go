package cli

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const staleEngramRuleBody = "# stale engram rule\nmem_save\n"

// engramDeselectedSelection is the sync selection a user gets after removing
// the engram component.
func engramDeselectedSelection() model.Selection {
	selection := BuildSyncSelection(SyncFlags{}, []model.AgentID{model.AgentClaudeCode})
	selection.Components = slices.DeleteFunc(selection.Components, func(c model.ComponentID) bool {
		return c == model.ComponentEngram
	})
	return selection
}

func seedStaleEngramRule(t *testing.T, home string) string {
	t.Helper()
	path := claude.RulePath(home, claude.RuleEngram)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(staleEngramRuleBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// backupHolds reports whether any snapshot archive under the backup root
// carries a file named base with exactly body.
func backupHolds(t *testing.T, home, base, body string) bool {
	t.Helper()
	archives, _ := filepath.Glob(filepath.Join(home, ".lsh", "backups", "*", "snapshot.tar.gz"))
	for _, archive := range archives {
		f, err := os.Open(archive)
		if err != nil {
			t.Fatal(err)
		}
		gz, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		for {
			header, err := tr.Next()
			if err != nil {
				break
			}
			if filepath.Base(header.Name) != base {
				continue
			}
			if raw, _ := io.ReadAll(tr); string(raw) == body {
				f.Close()
				return true
			}
		}
		f.Close()
	}
	return false
}

// Guards S4: a rule left from before engram was deselected is retired on a real
// sync, with a backup, and a repeat sync changes nothing.
func TestSyncRetiresStaleEngramRuleWhenEngramNotConfigured(t *testing.T) {
	home := t.TempDir()
	isolateSyncHome(t, home)
	rule := seedStaleEngramRule(t, home)

	first, err := RunSyncWithSelection(home, engramDeselectedSelection())
	if err != nil {
		t.Fatalf("first sync error = %v", err)
	}
	if _, statErr := os.Stat(rule); !os.IsNotExist(statErr) {
		t.Fatalf("stale engram rule still present after sync: %v", statErr)
	}
	if !backupHolds(t, home, claude.RuleEngram, staleEngramRuleBody) {
		t.Fatalf("no backup holds the removed rule")
	}
	if !slices.Contains(first.ChangedFiles, rule) {
		t.Fatalf("ChangedFiles = %v, want it to list %s", first.ChangedFiles, rule)
	}

	backups := countBackups(t, home)
	second, err := RunSyncWithSelection(home, engramDeselectedSelection())
	if err != nil {
		t.Fatalf("second sync error = %v", err)
	}
	if !second.NoOp {
		t.Fatalf("second sync NoOp = false, changed=%v", second.ChangedFiles)
	}
	if got := countBackups(t, home); got != backups {
		t.Fatalf("second sync backups = %d, want %d", got, backups)
	}
}

// Guards S4: the rule stays while Claude Code has engram configured, either as
// the user MCP entry or as the enabled plugin.
func TestSyncKeepsEngramRuleWhenEngramConfigured(t *testing.T) {
	cases := map[string]struct{ file, body string }{
		"mcp server": {".claude.json", `{"mcpServers":{"engram":{"command":"engram","args":["mcp"]}}}`},
		"plugin":     {filepath.Join(".claude", "settings.json"), `{"enabledPlugins":{"engram@engram":true}}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			isolateSyncHome(t, home)
			rule := seedStaleEngramRule(t, home)
			path := filepath.Join(home, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := RunSyncWithSelection(home, engramDeselectedSelection()); err != nil {
				t.Fatalf("sync error = %v", err)
			}
			raw, err := os.ReadFile(rule)
			if err != nil || !strings.Contains(string(raw), "mem_save") {
				t.Fatalf("engram rule must stay while configured: %q, %v", raw, err)
			}
		})
	}
}
