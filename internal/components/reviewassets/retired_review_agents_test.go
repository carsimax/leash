package reviewassets_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

var retiredReviewAgents = []string{"review-readability.md", "review-refuter.md", "review-reliability.md", "review-resilience.md", "review-risk.md"}

// seedRetiredReviewAgents writes the retired review agents the way an older
// install did: file bytes plus a ledger entry holding their hash. It returns
// the ledger path and the ledger parsed after the seed.
func seedRetiredReviewAgents(t *testing.T, home string, adapter agents.Adapter) string {
	t.Helper()
	dir := adapter.SubAgentsDir(home)
	ledgerFile := filepath.Join(dir, reviewassets.OwnershipLedgerFilename)
	data, err := os.ReadFile(ledgerFile)
	if err != nil {
		t.Fatal(err)
	}
	var ledger struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatal(err)
	}
	for _, name := range retiredReviewAgents {
		body := "retired agent " + name + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		ledger.Files[name] = sha(body)
	}
	encoded, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledgerFile, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return ledgerFile
}

func readLedgerFiles(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ledger struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatal(err)
	}
	return ledger.Files
}

func TestInstallNoLongerWritesReviewAgents(t *testing.T) {
	home, adapter, dir := claudeOwnershipDir(t)
	if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range retiredReviewAgents {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("install wrote retired agent %s: %v", name, err)
		}
		if _, ok := readLedgerFiles(t, filepath.Join(dir, reviewassets.OwnershipLedgerFilename))[name]; ok {
			t.Errorf("ledger owns retired agent %s", name)
		}
	}
	for _, name := range reviewassets.NativeAgentManifest[model.AgentClaudeCode] {
		if len(name) > 7 && name[:7] == "review-" {
			t.Errorf("manifest still ships %s", name)
		}
	}
}

func TestSyncRemovesOwnedUnmodifiedReviewAgentsAndKeepsEdited(t *testing.T) {
	home, adapter, dir := claudeOwnershipDir(t)
	if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	ledgerFile := seedRetiredReviewAgents(t, home, adapter)
	// The user edited review-risk.md after install: it must survive.
	edited := filepath.Join(dir, "review-risk.md")
	if err := os.WriteFile(edited, []byte("my own risk agent\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed {
		t.Fatalf("migration reported no change: %+v", result)
	}
	for _, name := range retiredReviewAgents {
		path := filepath.Join(dir, name)
		_, statErr := os.Lstat(path)
		if name == "review-risk.md" {
			if statErr != nil {
				t.Errorf("edited %s was removed: %v", name, statErr)
			}
			continue
		}
		if !os.IsNotExist(statErr) {
			t.Errorf("owned unmodified %s survived: %v", name, statErr)
		}
		if !containsFile(result.Files, path) {
			t.Errorf("result.Files misses removed %s: %v", name, result.Files)
		}
	}
	if data, _ := os.ReadFile(edited); string(data) != "my own risk agent\n" {
		t.Fatalf("edited agent changed: %q", data)
	}
	files := readLedgerFiles(t, ledgerFile)
	for _, name := range retiredReviewAgents {
		if _, ok := files[name]; ok {
			t.Errorf("ledger still lists %s", name)
		}
	}

	before := snapshotTree(t, home)
	second, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Changed || len(second.Files) != 0 {
		t.Fatalf("second sync not a no-op: %+v", second)
	}
	if after := snapshotTree(t, home); !reflect.DeepEqual(after, before) {
		t.Fatalf("second sync mutated files:\nbefore %v\nafter  %v", before, after)
	}
}

func TestNativeAgentFileNamesCoverRetiredReviewAgents(t *testing.T) {
	names := reviewassets.NativeAgentFileNames(model.AgentClaudeCode)
	for _, name := range retiredReviewAgents {
		if !containsFile(names, name) {
			t.Errorf("snapshot list misses retired %s", name)
		}
	}
}
