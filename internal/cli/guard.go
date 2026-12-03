package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// maxGuardPayloadBytes bounds the hook stdin payload; a Write of a large file
// can be big, but a hook payload larger than this is treated as malformed.
const maxGuardPayloadBytes = 8 << 20

// guardEvaluate is the rule engine; tests replace it to pin the output shape.
var guardEvaluate = guard.Evaluate

// RunGuard runs `lsh guard <subcommand>`; `pre-tool`, `post-tool`, `prompt` and `floor`.
func RunGuard(args []string, stdout io.Writer) error {
	return runGuard(args, os.Stdin, stdout, os.Stderr)
}

func runGuard(args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	if len(args) == 1 {
		switch args[0] {
		case "post-tool":
			return runGuardPostTool(stdin, stdout, stderr)
		case "prompt":
			return runGuardPrompt(stdin, stdout, stderr)
		}
	}
	if len(args) >= 1 && args[0] == "floor" {
		return runGuardFloor(args[1:], stdout, stderr)
	}
	if len(args) != 1 || args[0] != "pre-tool" {
		return fmt.Errorf("usage: lsh guard pre-tool|post-tool|prompt|floor")
	}
	// A panic would exit 2, which Claude Code treats as a blocking error; fail open instead.
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(stderr, "lsh guard: rule panicked, no decision: %v\n", r)
			err = nil
		}
	}()
	var in guard.Input
	// Fail open: Claude Code's own permissions still apply, and a broken guard
	// must not lock every tool.
	if err := json.NewDecoder(io.LimitReader(stdin, maxGuardPayloadBytes)).Decode(&in); err != nil {
		_, _ = fmt.Fprintf(stderr, "lsh guard: ignoring unreadable hook payload: %v\n", err)
		return nil
	}
	// A missing or unreadable state file means the default mode (full delegation), so the
	// guard enforces it; only an explicit "organic" turns the rule off.
	in.Home, _ = os.UserHomeDir()
	st, _ := state.Read(in.Home)
	in.FullDelegation = st.EffectiveOrchestratorMode() == state.OrchestratorModeFullDelegation
	d := guardEvaluate(in)
	if d.Action == guard.Allow {
		return nil
	}
	return json.NewEncoder(stdout).Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       string(d.Action),
		"permissionDecisionReason": d.Reason,
	}})
}
