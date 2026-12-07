package organicruntime_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// k8ForkRequestLimit caps how much of a request body the handler buffers.
const k8ForkRequestLimit = 8 << 20

// k8ForkBlock is one request content block: the probe fields plus text.
type k8ForkBlock struct {
	claudeProbeBlock
	Text string `json:"text"`
}

// k8ScanCurrentUserSuffix walks the trailing run of user messages, newest
// first, and reports the first child Read result found there and whether
// the probe task appears in it. Earlier turns never count.
func k8ScanCurrentUserSuffix(raw json.RawMessage, task string) (*claudeProbeBlock, bool) {
	var messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &messages) != nil {
		return nil, false
	}
	var child *claudeProbeBlock
	taskSeen := false
	for i := len(messages) - 1; i >= 0 && messages[i].Role == "user"; i-- {
		var text string
		if json.Unmarshal(messages[i].Content, &text) == nil {
			taskSeen = taskSeen || strings.Contains(text, task)
			continue
		}
		var blocks []k8ForkBlock
		if json.Unmarshal(messages[i].Content, &blocks) != nil {
			continue
		}
		for _, block := range blocks {
			if child == nil && block.Type == "tool_result" && block.ToolUseID == "child_probe" {
				found := block.claudeProbeBlock
				child = &found
			}
			if block.Type == "text" && strings.Contains(block.Text, task) {
				taskSeen = true
			}
		}
	}
	return child, taskSeen
}

// claudeForkComparisonHandler wraps the scripted fixture so a fork child,
// which inherits the parent's conversation including a placeholder result
// for the parent's own Agent call, is told apart from the parent finishing.
func claudeForkComparisonHandler(fixture *claudeSubagentFixture, marker string, childContext *bool, handlerMu *sync.Mutex) http.Handler {
	task := "Read the probe file at " + fixture.probe + " and return its text."
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerMu.Lock()
		defer handlerMu.Unlock()

		var body []byte
		if r.Method == http.MethodPost {
			data, err := io.ReadAll(io.LimitReader(r.Body, k8ForkRequestLimit))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			body = data
			r.Body = io.NopCloser(bytes.NewReader(data))
		}

		var request struct {
			Model string `json:"model"`
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
			Messages json.RawMessage `json:"messages"`
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/messages" && json.Unmarshal(body, &request) == nil {
			child, taskSeen := k8ScanCurrentUserSuffix(request.Messages, task)
			fixture.mu.Lock()
			switch {
			case child != nil && fixture.childRequested:
				// The child's own result wins even beside an inherited
				// parent placeholder in the same user message.
				fixture.childResult = string(child.Content)
				fixture.childError = child.IsError
				fixture.mu.Unlock()
				writeClaudeProbeResponse(w, request.Model, "", "", nil, "CHILD_DONE")
				return
			case taskSeen && fixture.parentCalls == 1 && !fixture.childRequested:
				fixture.childRequested = true
				for _, tool := range request.Tools {
					fixture.childTools = append(fixture.childTools, tool.Name)
				}
				*childContext = bytes.Contains(request.Messages, []byte(marker))
				fixture.mu.Unlock()
				writeClaudeProbeResponse(w, request.Model, "child_probe", "Read", map[string]any{"file_path": fixture.probe}, "")
				return
			}
			fixture.mu.Unlock()
		}
		fixture.ServeHTTP(w, r)
	})
}

func TestClaudeForkAndNamedReviewerToolBoundary(t *testing.T) {
	if testing.Short() || os.Getenv("LSH_CLAUDE_SUBAGENT_E2E") != "1" {
		t.Skip("set LSH_CLAUDE_SUBAGENT_E2E=1 for the local Claude subagent proof")
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	version, err := exec.Command(claude, "--version").Output()
	if err != nil || strings.TrimSpace(string(version)) != "2.1.289 (Claude Code)" {
		t.Fatalf("Claude version = %q, %v; this proof requires 2.1.289", version, err)
	}

	const (
		sentinel = "CLAUDE_FORK_READ_CONTROL_5251"
		marker   = "CLAUDE_PARENT_ONLY_CONTEXT_5251"
	)
	rows := []struct {
		name    string
		canRead bool
	}{
		{name: "fork", canRead: true},
		{name: "review-risk", canRead: false},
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
			probe := filepath.Join(home, "probe.txt")
			if err := os.WriteFile(probe, []byte(sentinel+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			fixture := &claudeSubagentFixture{agent: row.name, probe: probe}
			var handlerMu sync.Mutex
			var childContext bool
			server := httptest.NewServer(claudeForkComparisonHandler(fixture, marker, &childContext, &handlerMu))
			defer server.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := organicCommandContext(ctx, claude,
				"--print", "Parent-only context marker: "+marker+". Delegate the probe.",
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
				"--output-format", "stream-json",
				"--verbose",
				"--forward-subagent-text",
			)
			cmd.Dir = home
			// Fork mode on, and foreground scheduling so the client awaits
			// the child before the parent ends its turn.
			for _, entry := range claudeSubagentEnvironment(home, server.URL) {
				if !strings.HasPrefix(entry, "CLAUDE_CODE_FORK_SUBAGENT=") {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			cmd.Env = append(cmd.Env, "CLAUDE_CODE_FORK_SUBAGENT=1", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("comparison process: %v\n%s", err, stderr.String())
			}
			if stderr.Len() != 0 {
				t.Fatalf("unexpected stderr: %s", stderr.String())
			}

			parentDone, childRead := false, false
			scanner := bufio.NewScanner(&stdout)
			scanner.Buffer(make([]byte, 0, 64*1024), k8ForkRequestLimit)
			for scanner.Scan() {
				var event struct {
					Type            string `json:"type"`
					ParentToolUseID string `json:"parent_tool_use_id"`
					Result          string `json:"result"`
					IsError         bool   `json:"is_error"`
					Message         struct {
						Content []struct {
							Type string `json:"type"`
							ID   string `json:"id"`
							Name string `json:"name"`
						} `json:"content"`
					} `json:"message"`
				}
				if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
					t.Fatalf("invalid client event: %v", err)
				}
				switch {
				case event.Type == "result" && event.ParentToolUseID == "":
					parentDone = !event.IsError && event.Result == "PARENT_DONE"
				case event.Type == "assistant" && event.ParentToolUseID == "parent_probe":
					for _, block := range event.Message.Content {
						if block.Type == "tool_use" && block.ID == "child_probe" && block.Name == "Read" {
							childRead = true
						}
					}
				}
			}
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}

			handlerMu.Lock()
			defer handlerMu.Unlock()
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if !parentDone || len(fixture.errors) != 0 || fixture.parentCalls != 1 {
				t.Fatalf("parent completion=%t calls=%d protocol errors=%v", parentDone, fixture.parentCalls, fixture.errors)
			}

			hasSentinel := strings.Contains(fixture.childResult, sentinel)
			switch {
			case row.canRead:
				if !fixture.childRequested || !childRead || !childContext || !containsClaudeTool(fixture.childTools, "Read") ||
					fixture.childError || !hasSentinel {
					asyncAck := strings.Contains(fixture.parentResult, "Async agent launched")
					t.Fatalf("fork proof missing: child=%t readTrace=%t context=%t tools=%v error=%t sentinel=%t parentError=%t asyncAck=%t",
						fixture.childRequested, childRead, childContext, fixture.childTools, fixture.childError, hasSentinel,
						fixture.parentError, asyncAck)
				}
			case fixture.childRequested:
				if childContext || len(fixture.childTools) != 0 || !fixture.childError || hasSentinel {
					t.Fatalf("named reviewer inherited tools/context: tools=%v context=%t error=%t", fixture.childTools, childContext, fixture.childError)
				}
			default:
				if !fixture.parentError || !strings.Contains(strings.ToLower(fixture.parentResult), "zero tools") {
					t.Fatalf("named reviewer did not fail closed: %q", fixture.parentResult)
				}
			}

			if data, err := os.ReadFile(probe); err != nil || string(data) != sentinel+"\n" {
				t.Fatalf("probe file changed: %q, %v", data, err)
			}
		})
	}
}

// k8ServeFork posts one Messages request straight to the handler.
func k8ServeFork(t *testing.T, handler http.Handler, messages any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"model":    "haiku",
		"tools":    []map[string]string{{"name": "Agent"}, {"name": "Read"}},
		"messages": messages,
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(payload)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	return recorder
}

func k8NewForkHandler() http.Handler {
	var childContext bool
	return claudeForkComparisonHandler(&claudeSubagentFixture{agent: "fork", probe: "probe.txt"}, "parent-marker", &childContext, &sync.Mutex{})
}

func TestClaudeForkComparisonRoutesCurrentTask(t *testing.T) {
	const task = "Read the probe file at probe.txt and return its text."
	rows := []struct {
		name    string
		current []map[string]any
		want    string
	}{
		{
			name: "fork_inherited_parent_result",
			current: []map[string]any{
				{"type": "tool_result", "tool_use_id": "parent_probe", "content": "No tool output."},
				{"type": "text", "text": task},
			},
			want: `"name":"Read"`,
		},
		{
			name: "named_parent_failure",
			current: []map[string]any{
				{"type": "tool_result", "tool_use_id": "parent_probe", "content": "Cannot launch agent with zero tools", "is_error": true},
			},
			want: `"text":"PARENT_DONE"`,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			handler := k8NewForkHandler()
			launch := k8ServeFork(t, handler, []map[string]any{{"role": "user", "content": "parent-marker"}})
			if !strings.Contains(launch.Body.String(), `"name":"Agent"`) {
				t.Fatal("parent launch missing")
			}

			response := k8ServeFork(t, handler, []map[string]any{
				{"role": "user", "content": "parent-marker historical task: " + task},
				{"role": "assistant", "content": []map[string]any{
					{"type": "tool_use", "id": "parent_probe", "name": "Agent", "input": map[string]any{"prompt": task}},
				}},
				{"role": "user", "content": row.current},
			}).Body.String()
			if !strings.Contains(response, row.want) {
				t.Fatalf("current-turn response lacks %s", row.want)
			}
			switch row.name {
			case "fork_inherited_parent_result":
				if strings.Contains(response, "PARENT_DONE") {
					t.Fatal("inherited placeholder prematurely completed parent")
				}
			case "named_parent_failure":
				if strings.Contains(response, `"name":"Read"`) {
					t.Fatal("parent rejection was treated as a child request")
				}
			}
		})
	}
}

func TestClaudeForkComparisonRoutesChildCompletion(t *testing.T) {
	handler := k8NewForkHandler()
	send := func(content []map[string]any) string {
		t.Helper()
		return k8ServeFork(t, handler, []map[string]any{{"role": "user", "content": content}}).Body.String()
	}

	if !strings.Contains(send([]map[string]any{{"type": "text", "text": "parent-marker"}}), `"name":"Agent"`) {
		t.Fatal("parent launch missing")
	}
	if !strings.Contains(send([]map[string]any{
		{"type": "tool_result", "tool_use_id": "parent_probe", "content": "No tool output."},
		{"type": "text", "text": "Read the probe file at probe.txt and return its text."},
	}), `"name":"Read"`) {
		t.Fatal("child read missing")
	}
	completion := send([]map[string]any{
		{"type": "tool_result", "tool_use_id": "parent_probe", "content": "No tool output."},
		{"type": "tool_result", "tool_use_id": "child_probe", "content": "READ_SENTINEL"},
	})
	if !strings.Contains(completion, `"text":"CHILD_DONE"`) || strings.Contains(completion, "PARENT_DONE") {
		t.Fatal("child completion was shadowed by inherited parent placeholder")
	}
}
