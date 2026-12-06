package legacypilot_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance/legacypilot"
)

func contractHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func contractRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestContractInventory(t *testing.T) {
	want := []string{
		"orchestrator-delegation.md", "orchestrator-verification.md", "orchestrator-maintenance.md",
		"orchestrator-writer.md", "orchestrator-skills.md",
	}
	if !reflect.DeepEqual(legacypilot.ModuleFiles, want) {
		t.Fatalf("ModuleFiles = %v", legacypilot.ModuleFiles)
	}
	if legacypilot.LedgerName != ".lsh-orchestrator-module-ownership.json" {
		t.Fatalf("LedgerName = %q", legacypilot.LedgerName)
	}
}

func TestContractInstallLaysDownTheLegacyLayout(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(core), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(core, []byte("# Mine\n\nkeep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}

	prompt := contractRead(t, core)
	if !strings.HasPrefix(prompt, "# Mine\n\nkeep me\n\n<!-- lsh:orchestrator -->\n") {
		t.Fatalf("CLAUDE.md does not keep the user text ahead of the orchestrator block:\n%.120s", prompt)
	}
	at := -1
	for _, marker := range []string{
		"<!-- lsh:orchestrator -->", "<!-- /lsh:orchestrator -->", "<!-- lsh:agent-routing -->",
		"<!-- lsh:remote-authorization -->", "<!-- /lsh:remote-authorization -->", "<!-- /lsh:agent-routing -->",
	} {
		next := strings.Index(prompt, marker)
		if strings.Count(prompt, marker) != 1 || next < at {
			t.Fatalf("marker %s is missing, repeated or out of order", marker)
		}
		at = next
	}

	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 || !info.Mode().IsRegular() {
			t.Errorf("%s mode = %v, want a 0644 regular file", entry.Name(), info.Mode())
		}
		names = append(names, entry.Name())
	}
	want := append([]string{legacypilot.LedgerName}, legacypilot.ModuleFiles...)
	sort.Strings(want)
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("module directory holds %v, want %v", names, want)
	}

	sorted := append([]string(nil), legacypilot.ModuleFiles...)
	sort.Strings(sorted)
	ledger := "{\n  \"files\": {\n"
	for index, name := range sorted {
		content := "# legacy " + name + "\n"
		if got := contractRead(t, filepath.Join(dir, name)); got != content {
			t.Errorf("%s = %q, want %q", name, got, content)
		}
		ledger += "    \"" + name + "\": \"" + contractHash(content) + "\""
		if index < len(sorted)-1 {
			ledger += ","
		}
		ledger += "\n"
	}
	ledger += "  },\n  \"version\": 1\n}\n"
	if got := contractRead(t, filepath.Join(dir, legacypilot.LedgerName)); got != ledger {
		t.Fatalf("ledger =\n%s\nwant\n%s", got, ledger)
	}

	// A second install reproduces the same tree.
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	if contractRead(t, core) != prompt || contractRead(t, filepath.Join(dir, legacypilot.LedgerName)) != ledger {
		t.Fatal("a second Install changed the layout")
	}
}

func TestContractInstallRestoresEditedModulesAndLedger(t *testing.T) {
	home := t.TempDir()
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	module := filepath.Join(dir, legacypilot.ModuleFiles[0])
	if err := os.WriteFile(module, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, legacypilot.LedgerName), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	if got := contractRead(t, module); got != "# legacy "+legacypilot.ModuleFiles[0]+"\n" {
		t.Fatalf("module after reinstall = %q", got)
	}
	if got := contractRead(t, filepath.Join(dir, legacypilot.LedgerName)); !strings.HasPrefix(got, "{\n  \"files\": {\n") {
		t.Fatalf("ledger after reinstall = %q", got)
	}
}

func TestContractInstallFailsWhenTheConfigRootIsAFile(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".claude"), []byte("a file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := legacypilot.Install(home); err == nil {
		t.Fatal("Install over a file at the config root error = nil")
	}
	if got := contractRead(t, filepath.Join(home, ".claude")); got != "a file\n" {
		t.Fatalf("the file at the config root changed: %q", got)
	}
}
