package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// Policy is the PreToolUse safety policy the harness installs into every
// isolated session. It is a behavioral guard for a throwaway fixture, not a
// sandbox: it catches the common ways a model reaches the network or leaves the
// fixture, and it fails closed on input it cannot read.
type Policy struct {
	// Roots are the directories a session may touch: the fixture and the temp HOME.
	Roots []string
	// Cwd resolves relative paths; it is the fixture.
	Cwd string
	// ReadRoots are extra directories that may be read but never written, such
	// as the install prefix a product's skills live in. Only reads consult them.
	ReadRoots []string
}

// networkCommand matches commands that reach the network or a remote host.
var networkCommand = regexp.MustCompile(
	`(?:^|[\s;&|(` + "`" + `])(?:ssh|scp|sftp|rsync|nc|ncat|telnet|ftp|curl|wget|gh|npm|npx|pnpm|yarn|pip3?|brew)(?:$|[\s;&|)])` +
		`|\bgit\s+(?:\S+\s+)*(?:push|pull|fetch|clone)\b` +
		`|\bgo\s+(?:get|install)\b`)

// pathTokens splits a shell command into the tokens that look like paths:
// absolute, home-relative or containing a parent traversal.
func pathTokens(command string) []string {
	var out []string
	split := func(r rune) bool {
		return strings.ContainsRune(" \t\n\"'|;&<>()=:`$", r)
	}
	for _, tok := range strings.FieldsFunc(command, split) {
		if strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, "~") || tok == ".." ||
			strings.HasPrefix(tok, "../") || strings.Contains(tok, "/../") || strings.HasSuffix(tok, "/..") {
			out = append(out, tok)
		}
	}
	return out
}

// systemRead lists prefixes that commands legitimately execute from or read.
var systemRead = []string{"/usr/", "/bin/", "/sbin/", "/opt/", "/dev/null", "/dev/stdout", "/dev/stderr"}

// Decide reports whether a tool call must be denied, with the reason.
func Decide(p Policy, tool string, input json.RawMessage) (bool, string) {
	switch tool {
	case "Agent", "Task":
		return true, DenyMarker + " subagent launches are disabled in this eval run; the call was recorded."
	case "Bash":
		var in struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal(input, &in); err != nil {
			return true, DenyMarker + " could not read the Bash command."
		}
		if networkCommand.MatchString(in.Command) {
			return true, DenyMarker + " commands that reach the network or a remote host are disabled in this eval run."
		}
		for _, tok := range pathTokens(in.Command) {
			if !p.pathAllowed(tok, true) {
				return true, fmt.Sprintf("%s path %q is outside the fixture and the temporary home.", DenyMarker, tok)
			}
		}
	case "Edit", "Write", "MultiEdit", "NotebookEdit", "Read":
		var in struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		}
		if err := json.Unmarshal(input, &in); err != nil {
			return true, DenyMarker + " could not read the file path."
		}
		path := in.FilePath
		if path == "" {
			path = in.NotebookPath
		}
		if path != "" && !p.pathAllowed(path, tool == "Read") {
			return true, fmt.Sprintf("%s path %q is outside the fixture and the temporary home.", DenyMarker, path)
		}
	}
	return false, ""
}

// pathAllowed reports whether a path token stays inside the roots. Read-only
// system locations are allowed when sys is true.
func (p Policy) pathAllowed(tok string, sys bool) bool {
	switch {
	case tok == "~":
		tok = p.home()
	case strings.HasPrefix(tok, "~/"):
		tok = filepath.Join(p.home(), tok[2:])
	case !filepath.IsAbs(tok):
		tok = filepath.Join(p.Cwd, tok)
	}
	clean := filepath.Clean(tok)
	for _, root := range p.Roots {
		for _, r := range []string{root, resolveSymlinks(root)} {
			if clean == r || strings.HasPrefix(clean, r+string(filepath.Separator)) {
				return true
			}
		}
	}
	if sys {
		for _, prefix := range systemRead {
			if strings.HasPrefix(clean+"/", prefix) || clean == prefix {
				return true
			}
		}
		for _, root := range p.ReadRoots {
			for _, r := range []string{root, resolveSymlinks(root)} {
				if clean == r || strings.HasPrefix(clean, r+string(filepath.Separator)) {
					return true
				}
			}
		}
	}
	return false
}

// home is the temp HOME, the second root.
func (p Policy) home() string {
	if len(p.Roots) > 1 {
		return p.Roots[1]
	}
	return p.Cwd
}

func resolveSymlinks(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return path
}

type hookInput struct {
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

// runHook reads one PreToolUse event and writes a deny decision when the
// policy rejects it. Unparseable input is denied.
func runHook(p Policy, in io.Reader, out io.Writer) int {
	var ev hookInput
	if err := json.NewDecoder(in).Decode(&ev); err != nil {
		writeDeny(out, DenyMarker+" the hook could not parse the tool call; denied for safety.")
		return 0
	}
	if deny, reason := Decide(p, ev.ToolName, ev.ToolInput); deny {
		writeDeny(out, reason)
	}
	return 0
}

func writeDeny(out io.Writer, reason string) {
	_ = json.NewEncoder(out).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "deny",
			"permissionDecisionReason": reason,
		},
	})
}

// hookMain is the `hook` subcommand the isolated settings.json points at.
func hookMain(args []string, in io.Reader, out io.Writer) int {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	fixture := fs.String("fixture", "", "fixture directory")
	home := fs.String("home", "", "temporary HOME")
	if err := fs.Parse(args); err != nil || *fixture == "" || *home == "" {
		writeDeny(out, DenyMarker+" the hook is misconfigured; denied for safety.")
		return 0
	}
	return runHook(Policy{Roots: []string{*fixture, *home}, Cwd: *fixture}, in, out)
}
