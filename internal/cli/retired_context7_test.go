package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const managedContext7Entry = `{"command":"npx","args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"]}`

const engramEntryJSON = `{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}`

// seedRetiredContext7Home writes a state that still lists the retired context7
// component and a ~/.claude.json holding the managed entry beside an engram
// entry, a user server and unrelated keys Claude Code owns.
func seedRetiredContext7Home(t *testing.T, home, context7Entry string) string {
	t.Helper()
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{"claude-code"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentPersona, model.ComponentContext7},
		Persona:             "neutral",
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude.json")
	raw := `{"numStartups":42,"bigId":12345678901234567890,"projects":{"/x":{"allowedTools":[]}},"mcpServers":{"context7":` + context7Entry + `,"engram":` + engramEntryJSON + `,"mine":{"command":"mine"}}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readClaudeJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("~/.claude.json no longer parses: %v\n%s", err, raw)
	}
	return root
}

func stateListsContext7(t *testing.T, home string) bool {
	t.Helper()
	persisted, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	return persisted.ListsComponent(model.ComponentContext7)
}

func TestSyncCleansRetiredContext7OnceAndPreservesOtherKeys(t *testing.T) {
	home := retiredCleanupHome(t)
	path := seedRetiredContext7Home(t, home, managedContext7Entry)

	first, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}
	root := readClaudeJSON(t, path)
	servers := root["mcpServers"].(map[string]any)
	if _, ok := servers["context7"]; ok {
		t.Fatalf("managed context7 entry survived: %v", servers)
	}
	// Engram's entry and every other key are unchanged.
	gotEngram, _ := json.Marshal(servers["engram"])
	var wantEngram any
	_ = json.Unmarshal([]byte(engramEntryJSON), &wantEngram)
	wantBytes, _ := json.Marshal(wantEngram)
	if string(gotEngram) != string(wantBytes) {
		t.Fatalf("engram entry changed: %s, want %s", gotEngram, wantBytes)
	}
	if _, ok := servers["mine"]; !ok || root["numStartups"] != float64(42) {
		t.Fatalf("unrelated keys lost: %v", root)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "12345678901234567890") {
		t.Fatalf("large number was rewritten: %s", raw)
	}
	if !containsPath(first.ChangedFiles, path) {
		t.Errorf("%s not reported in ChangedFiles %v", path, first.ChangedFiles)
	}
	if stateListsContext7(t, home) {
		t.Fatal("context7 still in persisted state")
	}

	// A context7 entry added after the one-shot cleanup is left alone.
	root["mcpServers"].(map[string]any)["context7"] = json.RawMessage(managedContext7Entry)
	edited, _ := json.Marshal(root)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if !second.NoOp || second.FilesChanged != 0 {
		t.Fatalf("second sync = NoOp %v FilesChanged %d %v; want no-op", second.NoOp, second.FilesChanged, second.ChangedFiles)
	}
	if _, ok := readClaudeJSON(t, path)["mcpServers"].(map[string]any)["context7"]; !ok {
		t.Fatal("second sync removed context7 although state no longer lists it")
	}
}

func TestSyncKeepsUserEditedContext7ButDropsItFromState(t *testing.T) {
	home := retiredCleanupHome(t)
	path := seedRetiredContext7Home(t, home, `{"command":"npx","args":["-y","my-fork"],"env":{"K":"v"}}`)
	before, _ := os.ReadFile(path)

	if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatalf("user-edited entry file changed:\n%s", after)
	}
	if stateListsContext7(t, home) {
		t.Fatal("context7 still in state")
	}
}

func TestSyncWithoutContext7InStateLeavesEntryAlone(t *testing.T) {
	home := retiredCleanupHome(t)
	path := seedRetiredContext7Home(t, home, managedContext7Entry)
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, SelectionConfigured: true, Persona: "neutral"}); err != nil {
		t.Fatal(err)
	}
	result, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := readClaudeJSON(t, path)["mcpServers"].(map[string]any)["context7"]; !ok {
		t.Fatal("entry deleted although state does not list context7")
	}
	if planHasStep(result.Plan.Apply, retiredContext7StepID) {
		t.Fatal("cleanup step planned without context7 in state")
	}
}

func TestSyncDryRunShowsRetiredContext7CleanupWithoutWriting(t *testing.T) {
	home := retiredCleanupHome(t)
	path := seedRetiredContext7Home(t, home, managedContext7Entry)
	before, _ := os.ReadFile(path)

	result, err := RunSync([]string{"--agents", "claude-code", "--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !planHasStep(result.Plan.Apply, retiredContext7StepID) {
		t.Fatalf("dry-run plan lacks %s", retiredContext7StepID)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatal("dry-run wrote ~/.claude.json")
	}
	if out := RenderSyncReport(result); !strings.Contains(out, "Retired cleanup: context7") {
		t.Fatalf("sync dry-run report omits the cleanup:\n%s", out)
	}
	if !stateListsContext7(t, home) {
		t.Fatal("dry-run dropped context7 from state")
	}
}

func TestSyncContext7CleanupFailureKeepsIDInState(t *testing.T) {
	home := retiredCleanupHome(t)
	path := seedRetiredContext7Home(t, home, managedContext7Entry)
	// A directory where ~/.claude.json should be makes the cleanup fail.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSync([]string{"--agents", "claude-code"}); err == nil {
		t.Fatal("sync succeeded although ~/.claude.json could not be read")
	}
	if !pathExists(filepath.Join(path, "keep")) {
		t.Fatal("failed cleanup was not rolled back")
	}
	if !stateListsContext7(t, home) {
		t.Fatal("state dropped context7 although the cleanup failed")
	}
}

func TestInstallCleansRetiredContext7AndShowsItInDryRun(t *testing.T) {
	home := installTestHome(t)
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	path := seedRetiredContext7Home(t, home, managedContext7Entry)

	dry, err := RunInstall(claudeInstallArgs("--dry-run"), system.DetectionResult{})
	if err != nil {
		t.Fatal(err)
	}
	if out := RenderDryRun(dry); !strings.Contains(out, "Retired cleanup: context7") {
		t.Fatalf("install dry-run report omits the cleanup:\n%s", out)
	}
	if _, ok := readClaudeJSON(t, path)["mcpServers"].(map[string]any)["context7"]; !ok {
		t.Fatal("dry-run removed the entry")
	}

	if _, err := RunInstall(claudeInstallArgs(), system.DetectionResult{}); err != nil {
		t.Fatalf("install: %v", err)
	}
	servers := readClaudeJSON(t, path)["mcpServers"].(map[string]any)
	if _, ok := servers["context7"]; ok {
		t.Fatalf("install left the managed entry: %v", servers)
	}
	if _, ok := servers["mine"]; !ok {
		t.Fatalf("install dropped a user server: %v", servers)
	}
	if stateListsContext7(t, home) {
		t.Fatal("context7 still in state after install")
	}
}

func TestContext7IsAnUnknownComponent(t *testing.T) {
	_, err := normalizeComponents([]string{"context7"})
	if err == nil || !strings.Contains(err.Error(), `unsupported component "context7"`) {
		t.Fatalf("normalizeComponents(context7) error = %v, want unsupported component", err)
	}
}
