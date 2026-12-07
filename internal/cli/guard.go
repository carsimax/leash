package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

const guardUsage = "usage: lsh guard pre-tool|post-tool|prompt|floor"

// hookInputLimit caps how much stdin a hook reads.
const hookInputLimit = 8 << 20

// guardEvaluate is the rule engine of `lsh guard pre-tool`.
var guardEvaluate = guard.Evaluate

// RunGuard runs `lsh guard` with the process stdin and stderr.
func RunGuard(args []string, stdout io.Writer) error {
	return runGuard(args, os.Stdin, stdout, os.Stderr)
}

func runGuard(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New(guardUsage)
	}
	if args[0] == "floor" {
		return runGuardFloor(args[1:], stdout, stderr)
	}
	if len(args) != 1 {
		return errors.New(guardUsage)
	}
	switch args[0] {
	case "pre-tool":
		return runGuardPreTool(stdin, stdout, stderr)
	case "post-tool":
		return runGuardPostTool(stdin, stdout, stderr)
	case "prompt":
		return runGuardPrompt(stdin, stdout, stderr)
	}
	return errors.New(guardUsage)
}

// decodeHookInput decodes the first JSON value of at most hookInputLimit bytes
// of stdin. Empty input yields io.EOF.
func decodeHookInput(stdin io.Reader, v any) error {
	return json.NewDecoder(io.LimitReader(stdin, hookInputLimit)).Decode(v)
}

func reportUnreadablePayload(stderr io.Writer, err error) {
	_, _ = fmt.Fprintf(stderr, "lsh guard: ignoring unreadable hook payload: %v\n", err)
}

// writeHookLine encodes one hook output object on its own line. Map keys come
// out sorted and <, >, & are escaped, as Go's JSON encoder does by default.
func writeHookLine(stdout io.Writer, value any) {
	_ = json.NewEncoder(stdout).Encode(value)
}

// writeHookContext prints the additionalContext output of a hook event.
func writeHookContext(stdout io.Writer, event, context string) {
	writeHookLine(stdout, map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName":     event,
			"additionalContext": context,
		},
	})
}

func runGuardPreTool(stdin io.Reader, stdout, stderr io.Writer) (err error) {
	var in guard.Input
	if decodeErr := decodeHookInput(stdin, &in); decodeErr != nil {
		reportUnreadablePayload(stderr, decodeErr)
		return nil
	}
	in.Home, _ = os.UserHomeDir()
	in.FullDelegation = true

	defer func() {
		if recovered := recover(); recovered != nil {
			_, _ = fmt.Fprintf(stderr, "lsh guard: rule panicked, no decision: %v\n", recovered)
			err = nil
		}
	}()
	decision := guardEvaluate(in)
	if decision.Action == guard.Allow {
		return nil
	}
	writeHookLine(stdout, map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       string(decision.Action),
			"permissionDecisionReason": decision.Reason,
		},
	})
	return nil
}
