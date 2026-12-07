// Package guard holds the PreToolUse rules that lsh installs into Claude
// Code. Each rule inspects one tool call and either stays silent, asks the
// user for confirmation, or denies the call. The rules recognize literal
// command and path shapes only; they are not a sandbox.
package guard

// Input is the subset of a PreToolUse hook payload the rules read.
// FullDelegation and Home are filled in by the CLI glue, never decoded.
type Input struct {
	ToolName       string         `json:"tool_name"`
	ToolInput      map[string]any `json:"tool_input"`
	Cwd            string         `json:"cwd"`
	TranscriptPath string         `json:"transcript_path"`
	AgentID        string         `json:"agent_id,omitempty"`
	FullDelegation bool           `json:"-"`
	Home           string         `json:"-"`
}

// Action is a rule outcome.
type Action string

const (
	// Allow means the rule has no opinion.
	Allow Action = ""
	// Ask requests a human confirmation.
	Ask Action = "ask"
	// Deny blocks the call.
	Deny Action = "deny"
)

// Decision is the outcome of one rule or of the whole evaluation.
type Decision struct {
	Action Action
	Reason string
}

type check func(Input) Decision

// checks runs in this order; the first deny ends the evaluation.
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

// Evaluate runs every rule in order. A deny is returned immediately; otherwise
// the earliest ask is returned, or the zero Decision when no rule objected.
func Evaluate(in Input) Decision {
	var firstAsk Decision
	asked := false
	for _, rule := range checks {
		d := rule(in)
		switch d.Action {
		case Deny:
			return d
		case Ask:
			if !asked {
				firstAsk = d
				asked = true
			}
		}
	}
	return firstAsk
}

// shellCommand returns the command string of a Bash call, or "".
func shellCommand(in Input) string {
	if in.ToolName != "Bash" {
		return ""
	}
	cmd, _ := in.ToolInput["command"].(string)
	return cmd
}
