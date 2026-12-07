package oddsignal

import (
	"regexp"
	"strings"
)

var (
	g1TaskDocPath = regexp.MustCompile(`(^|/)(odd|lsh)/tasks/`)

	// g1CheckingPatterns recognize test, build, lint and CI-status commands.
	g1CheckingPatterns = []*regexp.Regexp{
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

// InferPhase maps a finished tool call to an ODD phase name, or "".
func InferPhase(tool string, input map[string]any) string {
	str := func(key string) string {
		s, _ := input[key].(string)
		return s
	}
	switch tool {
	case "Read", "Grep", "Glob", "LS", "WebFetch", "WebSearch",
		"mcp__codegraph__codegraph_explore", "mcp__codegraph__codegraph_query":
		return "exploring"
	case "AskUserQuestion":
		return "deciding"
	case "TodoWrite", "TaskCreate", "TaskUpdate":
		return "planning"
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		if g1TaskDocPath.MatchString(strings.ReplaceAll(str("file_path"), `\`, "/")) {
			return "planning"
		}
		return "implementing"
	case "Agent", "Task":
		switch str("subagent_type") {
		case "lsh-explore":
			return "exploring"
		case "lsh-work", "lsh-fix":
			return "implementing"
		case "lsh-verify":
			return "checking"
		}
		return ""
	case "Bash":
		return shellPhase(str("command"))
	}
	return ""
}

// shellPhase classifies a shell command as checking, exploring or neither.
func shellPhase(command string) string {
	for _, seg := range splitSegments(command) {
		if matchesAny(g1CheckingPatterns, strip(seg)) {
			return "checking"
		}
	}
	if ExploringCommand(command) {
		return "exploring"
	}
	return ""
}
