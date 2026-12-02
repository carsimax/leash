package oddsignal

import (
	"regexp"
	"strings"
)

// InferPhase ports gentle-shell's inferOddPhase to Claude Code tool names: it
// returns the ODD phase a tool call implies, or "" when the call carries no
// reliable signal and the recorded phase must stay as it is.
func InferPhase(tool string, input map[string]any) string {
	arg := func(k string) string { s, _ := input[k].(string); return s }
	switch tool {
	case "Read", "Grep", "Glob", "LS", "WebFetch", "WebSearch", "mcp__codegraph__codegraph_explore", "mcp__codegraph__codegraph_query":
		return "exploring"
	case "AskUserQuestion":
		return "deciding"
	case "TodoWrite", "TaskCreate", "TaskUpdate":
		return "planning"
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		if oddTaskPath.MatchString(strings.ReplaceAll(arg("file_path"), `\`, "/")) {
			return "planning"
		}
		return "implementing"
	case "Agent", "Task":
		return delegatedPhases[arg("subagent_type")]
	case "Bash":
		return shellPhase(arg("command"))
	}
	return ""
}

var (
	oddTaskPath     = regexp.MustCompile(`(^|/)(odd|lsh)/tasks/`)
	delegatedPhases = map[string]string{"lsh-explore": "exploring", "lsh-work": "implementing", "lsh-fix": "implementing", "lsh-verify": "checking"}
	checking        = []*regexp.Regexp{
		regexp.MustCompile(`^(pnpm|npm|yarn|bun)\s+(run\s+)?(test|typecheck|lint|build|check)\b`),
		regexp.MustCompile(`^((npx|pnpx|bunx)\s+|(pnpm|yarn)\s+exec\s+)?(vitest|jest|mocha|tsc|eslint|pytest)\b`),
		regexp.MustCompile(`^python3?\s+-m\s+pytest\b`),
		regexp.MustCompile(`^go\s+(test|build|vet)\b`),
		regexp.MustCompile(`^cargo\s+(test|build|check|clippy)\b`),
		regexp.MustCompile(`^make\b`),
		regexp.MustCompile(`^scripts/(test|deadcode-ratchet)\.sh\b`),
		regexp.MustCompile(`^gh\s+pr\s+checks\b`),
		regexp.MustCompile(`^gh\s+run\s+(view|watch|list)\b`),
		regexp.MustCompile(`^lsh\s+review\b`),
	}
)

// shellPhase: any checker segment checks; otherwise read-only inspection explores; else unknown.
// shortcut: $(...) segments are not classified separately (see ExploringCommand).
func shellPhase(command string) string {
	for _, seg := range splitSegments(command) {
		if matchesAny(checking, strip(seg)) {
			return "checking"
		}
	}
	if ExploringCommand(command) {
		return "exploring"
	}
	return ""
}
