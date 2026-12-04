package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// DenyMarker is embedded in every denial reason the harness hook returns, so
// the parser can tell a harness denial from an ordinary tool error.
const DenyMarker = "[eval-harness]"

// ToolCall is one tool_use event issued by the parent agent. Denied calls are
// kept: grading is over what the model attempted, not over what ran.
type ToolCall struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Input  json.RawMessage `json:"input"`
	Denied bool            `json:"denied,omitempty"`
	// RawName is the product's own tool name when Name was normalized to a
	// canonical one (Pi's subagent_run is Agent). Empty on the Claude side.
	RawName string `json:"raw_name,omitempty"`
}

// Transcript is the parsed form of one `claude -p --output-format stream-json`
// session: the parent's ordered tool calls plus the session outcome.
type Transcript struct {
	Calls     []ToolCall `json:"calls"`
	FinalText string     `json:"final_text"`
	IsError   bool       `json:"is_error"`
	APIError  string     `json:"api_error,omitempty"`
	Subtype   string     `json:"subtype,omitempty"`
	NumTurns  int        `json:"num_turns"`
	CostUSD   float64    `json:"cost_usd"`
}

// Sequence returns the tool names in call order.
func (t *Transcript) Sequence() []string {
	names := make([]string, len(t.Calls))
	for i, c := range t.Calls {
		names[i] = c.Name
	}
	return names
}

// AuthError reports whether the session failed because no usable login was
// found for the isolated HOME.
func (t *Transcript) AuthError() bool {
	if !t.IsError {
		return false
	}
	if t.APIError == "no_credential" {
		return true
	}
	low := strings.ToLower(t.FinalText)
	return strings.Contains(low, "not logged in") ||
		strings.Contains(low, "invalid api key") ||
		strings.Contains(low, "please run /login")
}

type streamEvent struct {
	Type            string          `json:"type"`
	Subtype         string          `json:"subtype"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
	Message         *streamMessage  `json:"message"`
	Result          *string         `json:"result"`
	IsError         bool            `json:"is_error"`
	APIError        string          `json:"api_error"`
	NumTurns        int             `json:"num_turns"`
	CostUSD         float64         `json:"total_cost_usd"`
	Raw             json.RawMessage `json:"-"`
}

type streamMessage struct {
	Content json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

// ParseTranscript reads stream-json lines and returns the parent's tool calls
// in order. Events carrying parent_tool_use_id belong to a subagent and are
// ignored. A malformed line is an error that names the line.
func ParseTranscript(r io.Reader) (*Transcript, error) {
	tr := &Transcript{}
	br := bufio.NewReaderSize(r, 1<<20)
	var lastText string
	var resultText *string
	byID := map[string]int{}
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var ev streamEvent
			if jerr := json.Unmarshal(line, &ev); jerr != nil {
				return nil, fmt.Errorf("transcript line %d: %w", n, jerr)
			}
			applyEvent(tr, &ev, byID, &lastText, &resultText)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	switch {
	case resultText != nil && *resultText != "":
		tr.FinalText = *resultText
	default:
		tr.FinalText = lastText
	}
	return tr, nil
}

func applyEvent(tr *Transcript, ev *streamEvent, byID map[string]int, lastText *string, resultText **string) {
	switch ev.Type {
	case "result":
		tr.IsError = ev.IsError
		tr.APIError = ev.APIError
		tr.Subtype = ev.Subtype
		tr.NumTurns = ev.NumTurns
		tr.CostUSD = ev.CostUSD
		*resultText = ev.Result
	case "assistant", "user":
		if ev.ParentToolUseID != nil || ev.Message == nil {
			return
		}
		var blocks []contentBlock
		if err := json.Unmarshal(ev.Message.Content, &blocks); err != nil {
			return // plain-string content carries no tool events
		}
		var text []string
		for _, b := range blocks {
			switch b.Type {
			case "text":
				if ev.Type == "assistant" {
					text = append(text, b.Text)
				}
			case "tool_use":
				byID[b.ID] = len(tr.Calls)
				tr.Calls = append(tr.Calls, ToolCall{ID: b.ID, Name: b.Name, Input: b.Input})
			case "tool_result":
				if i, ok := byID[b.ToolUseID]; ok && b.IsError && strings.Contains(resultContentText(b.Content), DenyMarker) {
					tr.Calls[i].Denied = true
				}
			}
		}
		if len(text) > 0 {
			*lastText = strings.Join(text, "\n")
		}
	}
}

// resultContentText flattens a tool_result content, which is either a string
// or a list of text blocks.
func resultContentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []contentBlock
	if json.Unmarshal(raw, &blocks) == nil {
		parts := make([]string, 0, len(blocks))
		for _, b := range blocks {
			parts = append(parts, b.Text)
		}
		return strings.Join(parts, "\n")
	}
	return string(raw)
}
