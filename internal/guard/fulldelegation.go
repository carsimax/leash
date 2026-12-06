package guard

import (
	"path/filepath"
	"strings"
)

const fullDelegationReason = "Full-delegation mode is on: the parent session does not edit repository files. " +
	"Launch an lsh-work writer (Agent tool, subagent_type: lsh-work) with an `## Allowed edit surfaces` section naming this path. " +
	"Only the user can change the orchestrator mode."

// editedPath returns the file an edit tool targets, or "" for any other tool.
func editedPath(in Input) string {
	key := "file_path"
	switch in.ToolName {
	case "Edit", "Write", "MultiEdit":
	case "NotebookEdit":
		key = "notebook_path"
	default:
		return ""
	}
	p, _ := in.ToolInput[key].(string)
	return p
}

// checkFullDelegation denies the primary session's file edits in full delegation mode,
// except feature documents and Claude Code memory and plan files.
// The CLI glue always sets the flag now that full delegation is the only mode;
// the guard keeps the field so its tests can still exercise the off path.
func checkFullDelegation(in Input) Decision {
	path := editedPath(in)
	if !in.FullDelegation || in.AgentID != "" || path == "" {
		return Decision{}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(in.Cwd, path)
	}
	path = filepath.Clean(path)
	if fullDelegationAllowed(path, in.Cwd, in.Home) {
		return Decision{}
	}
	return Decision{Action: Deny, Reason: fullDelegationReason}
}

func fullDelegationAllowed(path, cwd, home string) bool {
	if !strings.HasSuffix(path, ".md") {
		return fullDelegationInClaude(path, home)
	}
	for _, dir := range []string{"lsh/tasks", "odd/tasks"} {
		if cwd != "" && filepath.Dir(path) == filepath.Join(cwd, dir) {
			return true
		}
	}
	return fullDelegationInClaude(path, home)
}

func fullDelegationInClaude(path, home string) bool {
	if home == "" {
		return false
	}
	if strings.HasPrefix(path, filepath.Join(home, ".claude", "plans")+string(filepath.Separator)) {
		return true
	}
	rel, err := filepath.Rel(filepath.Join(home, ".claude", "projects"), path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts) >= 3 && parts[1] == "memory"
}
