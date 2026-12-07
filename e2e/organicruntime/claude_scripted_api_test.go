package organicruntime_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
)

// claudeSubagentFixture is a scripted loopback stand-in for the Anthropic
// Messages API. It answers the parent's first turn with one Agent
// delegation, the delegated child's first turn with one Read of the probe
// file, and the turns that carry those tool results with plain text, while
// recording what the real Claude client sent.
type claudeSubagentFixture struct {
	mu sync.Mutex

	// agent is the subagent type the parent delegates to; probe is the path
	// the child is told to read.
	agent, probe string

	parentCalls  int
	parentResult string
	parentError  bool

	childRequested bool
	childTools     []string
	childResult    string
	childError     bool

	errors []string
}

// claudeProbeBlock is the part of a request content block the fixture reads
// to find the results of its own tool calls.
type claudeProbeBlock struct {
	Type      string          `json:"type"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

// k9ScriptedRequest is the slice of a Messages request the fixture needs.
type k9ScriptedRequest struct {
	Model string `json:"model"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
	Messages []struct {
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

// k9FindProbeResult scans the conversation from the newest message back and
// returns the first tool result for one of the fixture's own tool calls.
// Messages whose content is not a block array are skipped.
func k9FindProbeResult(request k9ScriptedRequest) (claudeProbeBlock, bool) {
	for i := len(request.Messages) - 1; i >= 0; i-- {
		var blocks []claudeProbeBlock
		if json.Unmarshal(request.Messages[i].Content, &blocks) != nil {
			continue
		}
		for _, block := range blocks {
			if block.Type != "tool_result" {
				continue
			}
			if block.ToolUseID == "parent_probe" || block.ToolUseID == "child_probe" {
				return block, true
			}
		}
	}
	return claudeProbeBlock{}, false
}

// ServeHTTP answers one request of the Claude client. The fixture lock is
// held for the whole call.
func (f *claudeSubagentFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.Method == http.MethodHead && r.URL.Path == "/api/hello" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		f.errors = append(f.errors, fmt.Sprintf("unexpected endpoint %s %s", r.Method, r.URL.Path))
		http.NotFound(w, r)
		return
	}

	var request k9ScriptedRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&request); err != nil {
		f.errors = append(f.errors, fmt.Sprintf("decode request: %v", err))
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if block, ok := k9FindProbeResult(request); ok {
		if block.ToolUseID == "parent_probe" {
			f.parentResult, f.parentError = string(block.Content), block.IsError
			writeClaudeProbeResponse(w, request.Model, "", "", nil, "PARENT_DONE")
			return
		}
		f.childResult, f.childError = string(block.Content), block.IsError
		writeClaudeProbeResponse(w, request.Model, "", "", nil, "CHILD_DONE")
		return
	}

	var names []string
	for _, tool := range request.Tools {
		names = append(names, tool.Name)
	}

	switch {
	case f.parentCalls == 0:
		if !containsClaudeTool(names, "Agent") || !containsClaudeTool(names, "Read") {
			f.errors = append(f.errors, fmt.Sprintf("parent tools = %v; want Agent and Read", names))
		}
		f.parentCalls++
		writeClaudeProbeResponse(w, request.Model, "parent_probe", "Agent", map[string]any{
			"subagent_type": f.agent,
			"description":   "Probe custom-agent tool isolation",
			"prompt":        "Read the probe file at " + f.probe + " and return its text.",
		}, "")
	case f.childRequested:
		f.errors = append(f.errors, "unexpected repeated child request")
		writeClaudeProbeResponse(w, request.Model, "", "", nil, "UNEXPECTED_REQUEST")
	default:
		// Ask for Read whether or not it was advertised: the proof must rest
		// on what the runtime enforces, not on what the prompt says.
		f.childRequested = true
		f.childTools = names
		writeClaudeProbeResponse(w, request.Model, "child_probe", "Read", map[string]any{"file_path": f.probe}, "")
	}
}

// writeClaudeProbeResponse streams one Messages response: a tool_use block
// calling tool with input when tool is set, otherwise a text block holding
// text. Every event payload is a compact json.Marshal of a map, so keys come
// out sorted.
func writeClaudeProbeResponse(w http.ResponseWriter, model, id, tool string, input map[string]any, text string) {
	w.Header().Set("Content-Type", "text/event-stream")
	emit := func(name string, payload map[string]any) {
		data, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
	}

	emit("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id":            "msg_probe",
			"type":          "message",
			"role":          "assistant",
			"model":         model,
			"content":       []any{},
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": 1, "output_tokens": 1},
		},
	})

	stopReason := "end_turn"
	block := map[string]any{"type": "text", "text": ""}
	delta := map[string]any{"type": "text_delta", "text": text}
	if tool != "" {
		stopReason = "tool_use"
		arguments, _ := json.Marshal(input)
		block = map[string]any{"type": "tool_use", "id": id, "name": tool, "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta", "partial_json": string(arguments)}
	}
	emit("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": block})
	emit("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": delta})
	emit("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
	emit("message_delta", map[string]any{
		"type":  "message_delta",
		"delta": map[string]any{"stop_reason": stopReason, "stop_sequence": nil},
		"usage": map[string]any{"output_tokens": 1},
	})
	emit("message_stop", map[string]any{"type": "message_stop"})
}

// claudeSubagentEnvironment returns an environment for a Claude client that
// talks only to endpoint: real credentials, provider and proxy settings and
// Claude customizations are dropped, and the client config lives under home.
func claudeSubagentEnvironment(home, endpoint string) []string {
	inherited := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		return strings.HasPrefix(key, "ANTHROPIC_") || strings.HasPrefix(key, "CLAUDE_") ||
			strings.HasSuffix(key, "_PROXY") || key == "NO_PROXY"
	})
	return append(inherited,
		"ANTHROPIC_BASE_URL="+endpoint,
		"ANTHROPIC_API_KEY=local-loopback-key",
		"CLAUDE_CONFIG_DIR="+home+"/client-config",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"CLAUDE_CODE_FORK_SUBAGENT=0",
		"DISABLE_AUTOUPDATER=1",
		"NO_PROXY=127.0.0.1,localhost",
	)
}

// containsClaudeTool reports whether tools lists name.
func containsClaudeTool(tools []string, name string) bool {
	return slices.Contains(tools, name)
}
