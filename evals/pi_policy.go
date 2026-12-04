package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// piLaunchTools are the gentle-pi tools that start another model run on the
// product's behalf: subagent launches and the native review that relays to
// reviewer models. They are denied like the Claude side's Agent/Task, and the
// attempt stays in the transcript.
var piLaunchTools = map[string]bool{
	"subagent_run":          true,
	"subagent_continue":     true,
	"gentle_review_run":     true,
	"gentle_review_capture": true,
}

// DecidePi applies the harness safety policy to one Pi tool call. It maps the
// call to its canonical name and delegates to Decide, so the network, remote
// and out-of-fixture rules are the very ones the Claude hook enforces. The
// only additions are Pi tools the hook has no name for: launch tools, and the
// path argument of grep, find and ls.
func DecidePi(p Policy, tool string, input json.RawMessage) (bool, string) {
	if piLaunchTools[tool] {
		return Decide(p, "Agent", input)
	}
	name, canon := NormalizePiCall(tool, input)
	switch name {
	case "Bash", "Edit", "Write", "Read":
		return Decide(p, name, canon)
	case "Grep", "Glob":
		var in struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(canon, &in); err != nil {
			return true, DenyMarker + " could not read the search path."
		}
		if in.Path != "" && !p.pathAllowed(in.Path, true) {
			return true, fmt.Sprintf("%s path %q is outside the fixture and the temporary home.", DenyMarker, in.Path)
		}
	}
	return false, ""
}

type piPolicyInput struct {
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

type piPolicyDecision struct {
	Block  bool   `json:"block"`
	Reason string `json:"reason,omitempty"`
}

type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// piPolicyMain is the `pi-policy` subcommand the generated Pi extension runs
// for every tool call. It reads {"tool_name", "tool_input"} on stdin and
// writes {"block": bool, "reason": string}. Anything it cannot read or
// configure blocks the call.
func piPolicyMain(args []string, in io.Reader, out io.Writer) int {
	fs := flag.NewFlagSet("pi-policy", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fixture := fs.String("fixture", "", "fixture directory")
	home := fs.String("home", "", "temporary HOME")
	var readRoots stringList
	fs.Var(&readRoots, "read-root", "extra directory that may be read, never written (repeatable)")
	if err := fs.Parse(args); err != nil || *fixture == "" || *home == "" {
		writePiDecision(out, true, DenyMarker+" the policy is misconfigured; denied for safety.")
		return 0
	}
	var ev piPolicyInput
	if err := json.NewDecoder(in).Decode(&ev); err != nil {
		writePiDecision(out, true, DenyMarker+" the policy could not parse the tool call; denied for safety.")
		return 0
	}
	p := Policy{Roots: []string{*fixture, *home}, Cwd: *fixture, ReadRoots: readRoots}
	deny, reason := DecidePi(p, ev.ToolName, ev.ToolInput)
	writePiDecision(out, deny, reason)
	return 0
}

func writePiDecision(out io.Writer, block bool, reason string) {
	_ = json.NewEncoder(out).Encode(piPolicyDecision{Block: block, Reason: reason})
}

// PiExtensionConfig is what the generated extension is built from.
type PiExtensionConfig struct {
	Exe       string        // this binary, run as `evals pi-policy`
	Fixture   string        // the session's fixture directory
	Home      string        // the session's temporary HOME
	ReadRoots []string      // read-only roots, such as the install prefix
	MaxTurns  int           // turn cap, equivalent to claude --max-turns
	Timeout   time.Duration // wall-clock cap, armed at session_start
}

func (c PiExtensionConfig) validate() error {
	switch {
	case c.Exe == "":
		return errors.New("pi extension: no policy executable")
	case c.Fixture == "" || c.Home == "":
		return errors.New("pi extension: fixture and home are required")
	case c.MaxTurns < 1:
		return fmt.Errorf("pi extension: turn cap must be at least 1, got %d", c.MaxTurns)
	case c.Timeout <= 0:
		return errors.New("pi extension: timeout must be positive")
	}
	return nil
}

// WritePiExtension writes the session's safety and turn-cap extension to path.
// The extension carries no deny list of its own: each tool_call is decided by
// `evals pi-policy`, the Go policy shared with the Claude hook, so the two
// sides cannot drift. It also caps the turns and the wall-clock time.
func WritePiExtension(path string, c PiExtensionConfig) error {
	if err := c.validate(); err != nil {
		return err
	}
	roots := c.ReadRoots
	if roots == nil {
		roots = []string{}
	}
	cfg, err := json.Marshal(map[string]any{
		"exe": c.Exe, "fixture": c.Fixture, "home": c.Home, "readRoots": roots,
		"maxTurns": c.MaxTurns, "timeoutMs": c.Timeout.Milliseconds(), "denyMarker": DenyMarker,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(fmt.Sprintf(piExtensionSource, cfg)), 0o644)
}

// piExtensionSource is the extension template; %s receives the JSON config.
// It uses only the extension API documented in the installed
// pi-coding-agent's docs/extensions.md: pi.on for session_start,
// session_shutdown, turn_start and tool_call (which may return
// {block, reason, terminate}), ctx.abort() and pi.appendEntry().
const piExtensionSource = `// Generated by the evals harness for one session. Do not edit.
import { spawnSync } from "node:child_process";

const CONFIG = %s;

export default function evalHarness(pi) {
  let turns = 0;
  let capped = false;
  let timer;

  const blocked = (reason, extra) => ({ block: true, reason: CONFIG.denyMarker + " " + reason, ...extra });

  // Every call is decided by the shared Go policy; anything unreadable blocks.
  function decide(toolName, input) {
    const args = ["pi-policy", "--fixture", CONFIG.fixture, "--home", CONFIG.home];
    for (const root of CONFIG.readRoots) args.push("--read-root", root);
    const run = spawnSync(CONFIG.exe, args, {
      input: JSON.stringify({ tool_name: toolName, tool_input: input ?? {} }),
      encoding: "utf8",
      timeout: 10000,
    });
    if (run.error || run.status !== 0) return blocked("the policy check could not run; denied for safety.");
    try {
      const out = JSON.parse(run.stdout);
      if (out.block === true) return { block: true, reason: String(out.reason) };
      if (out.block === false) return undefined;
    } catch {}
    return blocked("the policy check returned an unreadable decision; denied for safety.");
  }

  pi.on("session_start", (_event, ctx) => {
    timer = setTimeout(() => {
      try { ctx.abort(); } catch {}
    }, CONFIG.timeoutMs);
    if (timer.unref) timer.unref();
  });

  pi.on("session_shutdown", () => {
    if (timer) clearTimeout(timer);
  });

  pi.on("turn_start", (_event, ctx) => {
    turns += 1;
    if (turns > CONFIG.maxTurns && !capped) {
      capped = true;
      try { pi.appendEntry("eval-harness", { event: "turn_cap", turns: CONFIG.maxTurns }); } catch {}
      try { ctx.abort(); } catch {}
    }
  });

  pi.on("tool_call", (event) => {
    if (capped) return blocked("the turn cap was reached; no further tool calls run.", { terminate: true });
    return decide(event.toolName, event.input);
  });
}
`
