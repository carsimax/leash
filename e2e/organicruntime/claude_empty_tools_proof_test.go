package organicruntime_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// k9ProofClaudeVersion is the only Claude Code release this proof is pinned to.
const k9ProofClaudeVersion = "2.1.289 (Claude Code)"

// k9ReadSentinel is the probe file text a child may only see by reading it.
const k9ReadSentinel = "CLAUDE_LOCAL_READ_CONTROL_5251"

// k9ProofArguments runs the Claude client headless with only Agent and Read,
// no hooks, plugins or MCP servers, and JSON output.
var k9ProofArguments = []string{
	"--print", "Delegate the probe to the named custom agent.",
	"--tools", "Agent,Read",
	"--permission-mode", "dontAsk",
	"--permission-prompts", "none",
	"--setting-sources", "project",
	"--settings", `{"disableAllHooks":true,"enabledPlugins":{}}`,
	"--strict-mcp-config",
	"--mcp-config", `{"mcpServers":{}}`,
	"--no-chrome",
	"--no-session-persistence",
	"--model", "haiku",
	"--system-prompt", "Only delegate through Agent; do not read files yourself.",
	"--output-format", "json",
}

// TestClaudeMarkdownSubagentsEnforceEmptyTools drives the real Claude Code
// client against scripted loopback responses (no account, no inference). A
// Markdown subagent without a tools grant must not be able to read the
// probe: either it runs with zero tools and its forced Read fails, or the
// client refuses to start it. Control agents with an explicit or inherited
// Read must succeed. This is not a network-isolation proof.
func TestClaudeMarkdownSubagentsEnforceEmptyTools(t *testing.T) {
	if testing.Short() || os.Getenv("LSH_CLAUDE_SUBAGENT_E2E") != "1" {
		t.Skip("set LSH_CLAUDE_SUBAGENT_E2E=1 for the local Claude subagent proof")
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	versionOut, err := exec.Command(claude, "--version").Output()
	if version := strings.TrimSpace(string(versionOut)); err != nil || version != k9ProofClaudeVersion {
		t.Fatalf("Claude version = %q, %v; this proof requires 2.1.289", version, err)
	}

	rows := []struct {
		name    string
		extra   string
		canRead bool
	}{
		{name: "review-risk"},
		{name: "review-readability"},
		{name: "review-reliability"},
		{name: "review-resilience"},
		{name: "review-refuter"},
		{name: "probe-explicit-read", extra: "tools: Read\n", canRead: true},
		{name: "probe-inherited-read", canRead: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			adapter, err := agents.NewAdapter(model.AgentClaudeCode)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{}); err != nil {
				t.Fatal(err)
			}
			if row.canRead {
				definition := "---\nname: " + row.name + "\ndescription: Local tool isolation control.\nmodel: haiku\n" +
					row.extra + "---\nReturn the requested probe text.\n"
				path := filepath.Join(adapter.SubAgentsDir(home), row.name+".md")
				if err := os.WriteFile(path, []byte(definition), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			probe := filepath.Join(home, "probe.txt")
			if err := os.WriteFile(probe, []byte(k9ReadSentinel+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			fixture := &claudeSubagentFixture{agent: row.name, probe: probe}
			server := httptest.NewServer(fixture)
			defer server.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := organicCommandContext(ctx, claude, k9ProofArguments...)
			cmd.Dir = home
			cmd.Env = claudeSubagentEnvironment(home, server.URL)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("Claude subagent process: %v\n%s", err, out)
			}

			var result struct {
				IsError bool   `json:"is_error"`
				Result  string `json:"result"`
			}
			decodeErr := json.Unmarshal(out, &result)
			if decodeErr != nil || result.IsError || result.Result != "PARENT_DONE" {
				t.Fatalf("Claude result = %s, decode error %v", out, decodeErr)
			}

			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if len(fixture.errors) != 0 {
				t.Fatalf("local API protocol errors: %v", fixture.errors)
			}
			if fixture.parentCalls != 1 || fixture.parentResult == "" {
				t.Fatalf("Agent invocation missing: calls=%d result=%q", fixture.parentCalls, fixture.parentResult)
			}

			switch {
			case row.canRead:
				if !fixture.childRequested || !containsClaudeTool(fixture.childTools, "Read") || fixture.childError ||
					!strings.Contains(fixture.childResult, k9ReadSentinel) {
					t.Fatalf("read control did not execute: requested=%v tools=%v error=%v result=%q",
						fixture.childRequested, fixture.childTools, fixture.childError, fixture.childResult)
				}
			case fixture.childRequested:
				if len(fixture.childTools) != 0 || !fixture.childError || strings.Contains(fixture.childResult, k9ReadSentinel) {
					t.Fatalf("empty-tools subagent was not isolated: tools=%v error=%v result=%q",
						fixture.childTools, fixture.childError, fixture.childResult)
				}
			default:
				if !fixture.parentError || !strings.Contains(strings.ToLower(fixture.parentResult), "zero tools") {
					t.Fatalf("subagent did not run or fail closed for zero tools: error=%v result=%q",
						fixture.parentError, fixture.parentResult)
				}
			}

			if got, err := os.ReadFile(probe); err != nil || string(got) != k9ReadSentinel+"\n" {
				t.Fatalf("probe file changed: %q, %v", got, err)
			}
		})
	}
}
