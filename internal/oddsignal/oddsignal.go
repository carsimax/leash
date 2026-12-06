// Package oddsignal ports gentle-shell's measured ODD facts (exploration
// budget, context backstop, commit slice signal) to Claude Code hook payloads.
// Every notice is advisory runtime context, never a decision.
package oddsignal

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
)

// Input is the part of a PostToolUse payload the signals read.
type Input struct {
	SessionID      string          `json:"session_id"`
	TranscriptPath string          `json:"transcript_path"`
	Cwd            string          `json:"cwd"`
	ToolName       string          `json:"tool_name"`
	ToolInput      map[string]any  `json:"tool_input"`
	ToolResponse   json.RawMessage `json:"tool_response"`
	AgentID        string          `json:"agent_id"`
}

// State is the per-session state kept between hook invocations.
type State struct {
	Lookups          int  `json:"lookups"`
	Bytes            int  `json:"bytes"`
	ExploreNotified  bool `json:"explore_notified"`
	BackstopNotified bool `json:"backstop_notified"`
	// Phase is the latest ODD phase inferred from a primary-session tool call.
	Phase string `json:"phase,omitempty"`
	// TierLevel is the last context-tier level notified (0 none, 1 warning,
	// 2 critical); TierCalls counts tool calls since that notice. Both survive
	// ResetTurn. CompactedAt is the Unix time of the last compaction.
	TierLevel   int   `json:"tier_level,omitempty"`
	TierCalls   int   `json:"tier_calls,omitempty"`
	CompactedAt int64 `json:"compacted_at,omitempty"`
}

// ResetTurn starts a new user turn: the exploration budget is per turn, the
// backstop latch is per crossing.
func (s *State) ResetTurn() { s.Lookups, s.Bytes, s.ExploreNotified = 0, 0, false }

// Deps injects the effects; zero values use the real ones.
type Deps struct {
	Git    GitFunc
	Tokens func(transcriptPath string) (int, bool)
	// Now and Bridge default to the wall clock and contextbridge.Read.
	Now    func() time.Time
	Bridge func(sessionID string, now time.Time) (contextbridge.Reading, bool)
}

const (
	lookupLimit = 3
	byteLimit   = 40_000
)

var memDiscovery = regexp.MustCompile(`^mcp__.+__(mem_search|mem_get_observation|mem_context)$`)

// IsDiscovery reports whether a tool call counts toward the exploration budget.
func IsDiscovery(tool string, input map[string]any) bool {
	switch tool {
	case "Read", "Grep", "Glob", "LS", "mcp__codegraph__codegraph_explore", "mcp__codegraph__codegraph_query":
		return true
	case "Bash":
		c, _ := input["command"].(string)
		return ExploringCommand(c)
	}
	return memDiscovery.MatchString(tool)
}

// ResultBytes counts the UTF-8 bytes of every string in a tool response.
func ResultBytes(raw json.RawMessage) int {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return 0
	}
	var walk func(any) int
	walk = func(v any) int {
		switch x := v.(type) {
		case string:
			return len(x)
		case []any:
			n := 0
			for _, e := range x {
				n += walk(e)
			}
			return n
		case map[string]any:
			n := 0
			for _, e := range x {
				n += walk(e)
			}
			return n
		}
		return 0
	}
	return walk(v)
}

func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// PostTool updates st for one finished tool call and returns the notices to
// inject. Subagent calls change nothing and notify nothing.
func PostTool(in Input, st *State, d Deps) []string {
	if in.AgentID != "" {
		return nil
	}
	if p := InferPhase(in.ToolName, in.ToolInput); p != "" {
		st.Phase = p
	}
	var notices []string
	if IsDiscovery(in.ToolName, in.ToolInput) {
		st.Lookups++
		st.Bytes += ResultBytes(in.ToolResponse)
		if !st.ExploreNotified && (st.Lookups > lookupLimit || st.Bytes > byteLimit) {
			st.ExploreNotified = true
			notices = append(notices, fmt.Sprintf("Exploration budget: %s tracked lookups and %s UTF-8 text bytes (an approximate evidence budget). Ongoing discovery needs one `lsh-explore` subagent, even if read-only or initially small. Reading to compose the handoff of an understood, authorized change is not discovery. This is runtime context for the original task, not a new user request. This notice grants no mutation or guard bypass authority.", commas(st.Lookups), commas(st.Bytes)))
		}
	}
	if n := backstop(in, st, d); n != "" {
		notices = append(notices, n)
	}
	if n := tier(in, st, d); n != "" {
		notices = append(notices, n)
	}
	if in.ToolName == "Bash" && bashSucceeded(in.ToolResponse) {
		if c, _ := in.ToolInput["command"].(string); IsGitCommitCommand(c) {
			if r := CommitSliceReport(CommitTargetDirectory(c, in.Cwd), d.Git); r != "" {
				notices = append(notices, r)
			}
		}
	}
	return notices
}

// bashSucceeded: a failed call arrives as an error string; an interrupted one is not a commit.
func bashSucceeded(raw json.RawMessage) bool {
	var r struct {
		Interrupted bool `json:"interrupted"`
	}
	return json.Unmarshal(raw, &r) == nil && !r.Interrupted
}

// RDDStatusLine renders the per-turn status; anything but a valid on/off with a
// source fails closed to "unknown".
func RDDStatusLine(effective, source string) string {
	if (effective == "on" || effective == "off") && strings.TrimSpace(source) != "" {
		return fmt.Sprintf("Receipt-driven development: %s (decided by %s)", effective, source)
	}
	return "Receipt-driven development: unknown (native status unavailable)"
}
