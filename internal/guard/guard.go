// Package guard evaluates Claude Code PreToolUse hook input against leash's
// runtime safety rules, ported from gentle-shell. It is not a sandbox: it
// recognizes literal, executable forms only.
package guard

// Input is the subset of the Claude Code PreToolUse hook payload the guard reads.
type Input struct {
	ToolName  string         `json:"tool_name"`
	ToolInput map[string]any `json:"tool_input"`
	Cwd       string         `json:"cwd"`
	// TranscriptPath lets the verifier admission measure the parent's context.
	TranscriptPath string `json:"transcript_path"`
	// AgentID is set when the call comes from a subagent; subagents get the
	// stricter child-safety rule (every recognized destructive command is denied).
	AgentID string `json:"agent_id,omitempty"`
	// FullDelegation and Home are set by the CLI glue, never by the payload.
	FullDelegation bool   `json:"-"`
	Home           string `json:"-"`
}

// Action is the permission decision returned to Claude Code.
type Action string

const (
	Allow Action = "" // no opinion: Claude Code's own permission flow continues
	// Ask hands the call to the human: Claude Code shows the reason and waits
	// for a confirmation. Only the sensitive-path and feature-document shrink rules ask; every other rule denies.
	Ask  Action = "ask"
	Deny Action = "deny"
)

// Decision is one check's verdict. A zero Decision means no opinion.
type Decision struct {
	Action Action
	Reason string
}

// check is one rule. Checks run in order; the first Deny wins over any Ask.
type check func(Input) Decision

// checks are defined in the rule files (destructive.go, sensitive.go, shrink.go,
// testlint.go, conflictmarkers.go).
var checks = []check{
	checkSensitivePaths,
	checkFullDelegation,
	checkDocShrink,
	checkDeliveredTest,
	checkDestructive,
	checkConflictMarkers,
	checkWriterAdmission,
	checkVerifierAdmission,
}

// Evaluate runs every check in order and returns the first Deny. When no check
// denies, it returns the first Ask so a human confirms; an Ask never
// short-circuits a later Deny. leash runs in gentle-shell's Super-YOLO mode, so
// the sensitive-path rule is the only one that asks for confirmation.
func Evaluate(in Input) Decision {
	var ask Decision
	for _, c := range checks {
		switch d := c(in); d.Action {
		case Deny:
			return d
		case Ask:
			if ask.Action != Ask {
				ask = d
			}
		}
	}
	return ask
}

// shellCommand returns the command of a Bash tool call, or "" for any other tool.
func shellCommand(in Input) string {
	if in.ToolName != "Bash" {
		return ""
	}
	cmd, _ := in.ToolInput["command"].(string)
	return cmd
}
