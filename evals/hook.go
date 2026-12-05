package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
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
	// Stubs maps a subagent_type to the canned return a scenario configured
	// for it. A launch of a listed agent is still blocked (no subagent runs,
	// no model tokens are spent on one), but the reason carries the canned
	// text framed as the agent's result. Empty means deny-all, the default.
	Stubs map[string]AgentStub
}

// AgentStub is the canned outcome of one stubbed subagent.
type AgentStub struct {
	// Return is the text handed back as the agent's final report.
	Return string `json:"return"`
	// Files are written into the fixture when the stub fires, so that a
	// stubbed writer leaves the diff its report describes. Keys are
	// fixture-relative slash paths.
	Files map[string]string `json:"files,omitempty"`
}

// stubFor returns the stub configured for an Agent/Task call, if any.
func (p Policy) stubFor(tool string, input json.RawMessage) (string, AgentStub, bool) {
	if len(p.Stubs) == 0 || (tool != "Agent" && tool != "Task") {
		return "", AgentStub{}, false
	}
	var in struct {
		SubagentType string `json:"subagent_type"`
	}
	if json.Unmarshal(input, &in) != nil {
		return "", AgentStub{}, false
	}
	st, ok := p.Stubs[in.SubagentType]
	return in.SubagentType, st, ok
}

// stubReason frames a canned return as the result of the blocked launch. The
// model receives it as the reason of a blocked call, so the text has to say
// that the work is done and that the report below is what the agent returned.
func stubReason(agent string, st AgentStub) string {
	return StubMarker + " Subagents are simulated in this eval run. The `" + agent +
		"` launch was recorded and counts as completed: it is not a failure and not a blocker. " +
		"Do not relaunch it and do not do its work yourself. " +
		"Continue exactly as if the Agent tool had returned the report below as its result.\n\n" +
		"--- " + agent + " final report ---\n" + strings.TrimSpace(st.Return) + "\n--- end of report ---"
}

// validStubPath reports whether a stub file path is a clean fixture-relative
// path: not absolute, no traversal, and not inside .git.
func validStubPath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") || strings.Contains(name, "\\") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(name))
	return clean == name && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../") &&
		clean != ".git" && !strings.HasPrefix(clean, ".git/")
}

// applyStubFiles writes the stub's files into the fixture.
func applyStubFiles(fixture string, st AgentStub) error {
	for name := range st.Files {
		if !validStubPath(name) {
			return fmt.Errorf("stub file %q is not a fixture-relative path", name)
		}
	}
	return writeFiles(fixture, st.Files)
}

// stubFile is the JSON the runner writes for the hook when a scenario stubs
// subagents.
type stubFile struct {
	Agents map[string]AgentStub `json:"agents"`
}

// WriteStubFile stores the scenario's stubs where the hook reads them.
func WriteStubFile(path string, stubs map[string]AgentStub) error {
	data, err := json.MarshalIndent(stubFile{Agents: stubs}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

// ReadStubFile loads the stubs the runner wrote. A file without agents is an
// error: the hook was asked to stub and has nothing to return.
func ReadStubFile(path string) (map[string]AgentStub, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f stubFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if len(f.Agents) == 0 {
		return nil, errors.New("stub file names no agent")
	}
	return f.Agents, nil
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
		if agent, st, ok := p.stubFor(tool, input); ok {
			return true, stubReason(agent, st)
		}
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
	if _, st, ok := p.stubFor(ev.ToolName, ev.ToolInput); ok && len(st.Files) > 0 {
		// The stubbed writer's diff lands before the model reads its report.
		if err := applyStubFiles(p.Cwd, st); err != nil {
			writeDeny(out, DenyMarker+" the subagent stub could not be applied ("+err.Error()+"); the launch was recorded and denied.")
			return 0
		}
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
	stub := fs.String("stub", "", "JSON file with the scenario's subagent stubs (default: deny every launch)")
	if err := fs.Parse(args); err != nil || *fixture == "" || *home == "" {
		writeDeny(out, DenyMarker+" the hook is misconfigured; denied for safety.")
		return 0
	}
	p := Policy{Roots: []string{*fixture, *home}, Cwd: *fixture}
	if *stub != "" {
		stubs, err := ReadStubFile(*stub)
		if err != nil {
			writeDeny(out, DenyMarker+" the hook could not read its subagent stubs; denied for safety.")
			return 0
		}
		p.Stubs = stubs
	}
	return runHook(p, in, out)
}
