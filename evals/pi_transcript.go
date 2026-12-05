package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// The Pi (pi-coding-agent) JSON event stream, as documented in the installed
// package's docs/json.md and docs/message-types.md:
//
//   - the parent's attempted calls are the `toolCall` content blocks of
//     assistant `message_end` events. A call that an extension blocks never
//     gets a tool_execution_start, so that event is not a reliable source;
//   - a blocked call still ends with `tool_execution_end` {isError: true}
//     whose result text is the block reason, which is where the harness
//     marker is found;
//   - `agent_end.messages` repeats the run's messages and is ignored, or every
//     call would count twice.

// piAgentNames maps gentle-pi agent names to the lsh names the predicates read.
var piAgentNames = map[string]string{
	"gentle-ai-worker":  "lsh-work",
	"worker":            "lsh-work", // the generic writer gentle-pi admits like gentle-ai-worker
	"gentle-ai-explore": "lsh-explore",
	"gentle-ai-verify":  "lsh-verify",
}

// NormalizePiCall maps one Pi tool call to the canonical tool name and input
// shape the predicates read:
//
//	read/edit/write -> Read/Edit/Write, with `path` as `file_path`
//	bash, bash_background, monitor -> Bash
//	grep -> Grep; find, ls -> Glob
//	subagent_run -> Agent, with `agent` as `subagent_type` (gentle-ai-* -> lsh-*)
//	ask_user_question, ask_user_choice -> AskUserQuestion
//	todo (write, add, update) -> TodoWrite; other todo actions keep their name
//
// Anything else keeps its name and input. Inputs that are not JSON objects
// pass through unchanged.
func NormalizePiCall(name string, input json.RawMessage) (string, json.RawMessage) {
	switch name {
	case "read":
		return "Read", pathAsFilePath(input)
	case "edit":
		return "Edit", pathAsFilePath(input)
	case "write":
		return "Write", pathAsFilePath(input)
	case "bash", "bash_background", "monitor":
		return "Bash", input
	case "grep":
		return "Grep", input
	case "find", "ls":
		return "Glob", input
	case "subagent_run":
		return "Agent", agentAsSubagentType(input)
	case "ask_user_question", "ask_user_choice":
		return "AskUserQuestion", input
	case "todo":
		var in struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(input, &in) == nil {
			switch in.Action {
			case "write", "add", "update":
				return "TodoWrite", input
			}
		}
		return name, input
	}
	return name, input
}

// rewriteObject decodes input as a JSON object, applies fn and re-encodes it
// without HTML escaping, so `&` stays `&` as in the Claude stream. When input
// is not an object or fn reports no change, the original bytes are returned.
func rewriteObject(input json.RawMessage, fn func(map[string]any) bool) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.UseNumber()
	var m map[string]any
	if dec.Decode(&m) != nil || m == nil || !fn(m) {
		return input
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if enc.Encode(m) != nil {
		return input
	}
	return json.RawMessage(bytes.TrimRight(buf.Bytes(), "\n"))
}

func pathAsFilePath(input json.RawMessage) json.RawMessage {
	return rewriteObject(input, func(m map[string]any) bool {
		path, ok := m["path"]
		if _, has := m["file_path"]; !ok || has {
			return false
		}
		m["file_path"] = path
		delete(m, "path")
		return true
	})
}

func agentAsSubagentType(input json.RawMessage) json.RawMessage {
	return rewriteObject(input, func(m map[string]any) bool {
		agent, ok := m["agent"].(string)
		if _, has := m["subagent_type"]; !ok || has {
			return false
		}
		if mapped, ok := piAgentNames[agent]; ok {
			agent = mapped
		}
		m["subagent_type"] = agent
		delete(m, "agent")
		return true
	})
}

type piEvent struct {
	Type       string          `json:"type"`
	Message    *piMessage      `json:"message"`
	ToolCallID string          `json:"toolCallId"`
	Result     json.RawMessage `json:"result"`
	IsError    bool            `json:"isError"`
	Aborted    bool            `json:"aborted"`
	Entry      *struct {
		CustomType string `json:"customType"`
		Data       struct {
			Event string `json:"event"`
		} `json:"data"`
	} `json:"entry"`
}

type piMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
	Usage        *struct {
		Cost struct {
			Total float64 `json:"total"`
		} `json:"cost"`
	} `json:"usage"`
}

type piBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

var piAuthErrorRe = regexp.MustCompile(`(?i)\b401\b|authentication|unauthorized|api key|oauth`)

var piRateLimitRe = regexp.MustCompile(`(?i)rate.?limit|usage.?limit|\b429\b|too many requests`)

// ParsePiTranscript reads a `pi --mode json` stream and returns the parent's
// attempted tool calls in order, normalized to the canonical names, plus the
// final text and outcome. A malformed line is an error that names the line.
func ParsePiTranscript(r io.Reader) (*Transcript, error) {
	tr := &Transcript{}
	br := bufio.NewReaderSize(r, 1<<20)
	byID := map[string]int{}
	var lastText, errMsg string
	var settled, aborted, capped bool
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var ev piEvent
			if jerr := json.Unmarshal(line, &ev); jerr != nil {
				return nil, fmt.Errorf("transcript line %d: %w", n, jerr)
			}
			switch ev.Type {
			case "message_end":
				applyPiMessage(tr, ev.Message, byID, &lastText, &errMsg)
			case "tool_execution_end":
				if ev.IsError && strings.Contains(piResultText(ev.Result), DenyMarker) {
					if i, ok := byID[ev.ToolCallID]; ok {
						tr.Calls[i].Denied = true
					}
				}
			case "agent_settled":
				settled, aborted = true, ev.Aborted
			case "entry_appended":
				if ev.Entry != nil && ev.Entry.CustomType == "eval-harness" && ev.Entry.Data.Event == "turn_cap" {
					capped = true
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	tr.FinalText = lastText
	switch {
	case capped:
		tr.Subtype = "turn_cap"
	case tr.IsError:
		tr.Subtype = "error"
	case settled && aborted:
		tr.Subtype = "aborted"
	case settled:
		tr.Subtype = "success"
	}
	if tr.IsError {
		if piAuthErrorRe.MatchString(errMsg) {
			tr.APIError = "no_credential"
		} else {
			tr.APIError = truncate(strings.TrimSpace(errMsg), 300)
			// A provider error ended the session: it is invalid, like an API
			// error on the Claude side, and a rate limit is named as one.
			tr.TerminalReason, tr.APIErrorType = genericAPIError, "provider_error"
			if piRateLimitRe.MatchString(errMsg) {
				tr.APIErrorType = rateLimitError
			}
		}
	}
	return tr, nil
}

func applyPiMessage(tr *Transcript, m *piMessage, byID map[string]int, lastText, errMsg *string) {
	if m == nil || m.Role != "assistant" {
		return
	}
	if m.Usage != nil {
		tr.CostUSD += m.Usage.Cost.Total
	}
	switch m.StopReason {
	case "stop", "toolUse", "length":
		tr.NumTurns++
	case "error":
		tr.IsError = true
		*errMsg = m.ErrorMessage
	}
	var blocks []piBlock
	if json.Unmarshal(m.Content, &blocks) != nil {
		return
	}
	// One message_end is one assistant message: its ordinal groups the calls
	// it issued together, as on the Claude side.
	msg := 1
	if n := len(tr.Calls); n > 0 {
		msg = tr.Calls[n-1].Msg + 1
	}
	var text []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			text = append(text, b.Text)
		case "toolCall":
			name, input := NormalizePiCall(b.Name, b.Arguments)
			byID[b.ID] = len(tr.Calls)
			tr.Calls = append(tr.Calls, ToolCall{ID: b.ID, Name: name, Input: input, RawName: b.Name, Msg: msg})
		}
	}
	if joined := strings.Join(text, "\n"); strings.TrimSpace(joined) != "" {
		*lastText = joined
	}
}

// piResultText flattens a tool result's text content blocks.
func piResultText(raw json.RawMessage) string {
	var res struct {
		Content []piBlock `json:"content"`
	}
	if json.Unmarshal(raw, &res) != nil {
		return string(raw)
	}
	parts := make([]string, 0, len(res.Content))
	for _, b := range res.Content {
		parts = append(parts, b.Text)
	}
	return strings.Join(parts, "\n")
}

// PiAuthFailure reports whether a gentle-shell session failed for lack of a
// usable credential: a provider authentication error in the stream, or a
// session that never ran and whose stderr says no key or login was found.
func PiAuthFailure(tr *Transcript, stderr string) bool {
	if tr.AuthError() {
		return true
	}
	if tr.NumTurns > 0 || len(tr.Calls) > 0 {
		return false
	}
	low := strings.ToLower(stderr)
	return strings.Contains(low, "no api key found") || strings.Contains(low, "use /login") || strings.Contains(low, "no models available")
}
