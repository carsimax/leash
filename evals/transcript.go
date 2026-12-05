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

// DenyMarker is embedded in every denial reason the harness hook returns, so
// the parser can tell a harness denial from an ordinary tool error.
const DenyMarker = "[eval-harness]"

// StubMarker opens the reason the hook returns for a subagent launch a
// scenario stubs: the call is blocked, and the reason carries the canned text
// framed as the agent's result. It does not contain DenyMarker.
const StubMarker = "[eval-harness-stub]"

// ToolCall is one tool_use event issued by the parent agent. Denied calls are
// kept: grading is over what the model attempted, not over what ran.
type ToolCall struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Input  json.RawMessage `json:"input"`
	Denied bool            `json:"denied,omitempty"`
	// Stubbed marks a subagent launch the harness answered with a scenario's
	// canned return instead of a plain denial.
	Stubbed bool `json:"stubbed,omitempty"`
	// Msg is the 1-based ordinal of the assistant message that issued the
	// call; calls sharing it were issued together. 0 means unknown.
	Msg int `json:"msg,omitempty"`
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
	// APIErrorType, APIErrorStatus and TerminalReason describe a session the
	// API ended (for example rate_limit_error, 429, api_error).
	APIErrorType   string  `json:"api_error_type,omitempty"`
	APIErrorStatus int     `json:"api_error_status,omitempty"`
	TerminalReason string  `json:"terminal_reason,omitempty"`
	Subtype        string  `json:"subtype,omitempty"`
	NumTurns       int     `json:"num_turns"`
	CostUSD        float64 `json:"cost_usd"`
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

// Error types and codes the harness reacts to.
const (
	rateLimitError    = "rate_limit_error"
	usageLimitReached = "usage_limit_reached"
	genericAPIError   = "api_error"
)

// InvalidSession reports whether the API ended the session, with the error
// type. Such a session says nothing about the guidance: the model did not get
// to act, so it is neither a pass nor a fail. The rule: the final result has
// is_error true and carries an api_error_type, or a terminal_reason of
// api_error. The type falls back to the api_error code, then to "api_error".
// A missing credential is not covered: AuthError stops the run instead.
func (t *Transcript) InvalidSession() (string, bool) {
	if !t.IsError || (t.APIErrorType == "" && t.TerminalReason != genericAPIError) {
		return "", false
	}
	switch {
	case t.APIErrorType != "":
		return t.APIErrorType, true
	case t.APIError != "":
		return t.APIError, true
	}
	return genericAPIError, true
}

// errorText is the text of a failed session: the result text, or the error
// message when there is none.
func (t *Transcript) errorText() string {
	if strings.TrimSpace(t.FinalText) != "" {
		return t.FinalText
	}
	return t.APIError
}

var usageLimitRe = regexp.MustCompile(`(?i)usage.?limit|hit your .{0,30}limit`)

// UsageLimit reports whether the session ended on the account's usage limit:
// the usage_limit_reached code, or a provider message that says so.
func (t *Transcript) UsageLimit() bool {
	if _, bad := t.InvalidSession(); !bad {
		return false
	}
	return t.APIError == usageLimitReached || usageLimitRe.MatchString(t.APIError)
}

type streamEvent struct {
	Type            string          `json:"type"`
	Subtype         string          `json:"subtype"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
	Message         *streamMessage  `json:"message"`
	Result          *string         `json:"result"`
	IsError         bool            `json:"is_error"`
	APIError        string          `json:"api_error"`
	APIErrorType    string          `json:"api_error_type"`
	APIErrorStatus  int             `json:"api_error_status"`
	TerminalReason  string          `json:"terminal_reason"`
	NumTurns        int             `json:"num_turns"`
	CostUSD         float64         `json:"total_cost_usd"`
	Raw             json.RawMessage `json:"-"`
}

type streamMessage struct {
	// ID is the API message id. Claude Code emits one assistant event per
	// content block, so parallel tool calls arrive as several events that
	// share it.
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
}

// msgCounter numbers the parent's assistant messages. Events that repeat the
// previous non-empty message id continue that message; an event without an id
// is a message of its own.
type msgCounter struct {
	n    int
	last string
}

func (m *msgCounter) next(id string) int {
	if id == "" || id != m.last {
		m.n++
	}
	m.last = id
	return m.n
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
	msgs := &msgCounter{}
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var ev streamEvent
			if jerr := json.Unmarshal(line, &ev); jerr != nil {
				return nil, fmt.Errorf("transcript line %d: %w", n, jerr)
			}
			applyEvent(tr, &ev, byID, msgs, &lastText, &resultText)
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

func applyEvent(tr *Transcript, ev *streamEvent, byID map[string]int, msgs *msgCounter, lastText *string, resultText **string) {
	switch ev.Type {
	case "result":
		tr.IsError = ev.IsError
		tr.APIError = ev.APIError
		tr.APIErrorType = ev.APIErrorType
		tr.APIErrorStatus = ev.APIErrorStatus
		tr.TerminalReason = ev.TerminalReason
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
		msg := 0
		if ev.Type == "assistant" {
			msg = msgs.next(ev.Message.ID)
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
				tr.Calls = append(tr.Calls, ToolCall{ID: b.ID, Name: b.Name, Input: b.Input, Msg: msg})
			case "tool_result":
				i, ok := byID[b.ToolUseID]
				if !ok {
					continue
				}
				res := resultContentText(b.Content)
				if strings.Contains(res, StubMarker) {
					tr.Calls[i].Stubbed = true
				} else if b.IsError && strings.Contains(res, DenyMarker) {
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
