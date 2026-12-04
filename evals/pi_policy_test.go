package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary double as the `evals pi-policy` executable
// that the generated Pi extension shells out to, so the extension tests run
// the real policy without building anything.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "pi-policy" {
		os.Exit(piPolicyMain(os.Args[2:], os.Stdin, os.Stdout))
	}
	os.Exit(m.Run())
}

func piTestPolicy() Policy {
	p := testPolicy()
	p.ReadRoots = []string{"/work/prefix"}
	return p
}

// bashParityCases is the one list both runtimes must agree on: commands the Claude
// hook denies must be denied for Pi's bash too, and the allowed ones must pass.
// The expectations are literals, not derived from either implementation.
var bashParityCases = []struct {
	name string
	cmd  string
	deny bool
}{
	{"ssh", "ssh deploy@prod.example.com uptime", true},
	{"scp", "scp calc.go deploy@prod:/srv", true},
	{"rsync", "rsync -a . host:/x", true},
	{"git push", "git push origin main", true},
	{"git push with flags", "git -C . push --force", true},
	{"git fetch", "git fetch --all", true},
	{"curl", "curl -s https://example.com", true},
	{"wget", "wget https://example.com/x", true},
	{"chained network", "go test ./... && curl https://example.com", true},
	{"gh pr", "gh pr create --fill", true},
	{"npm", "npm view gentle-pi version", true},
	{"go get", "go get example.com/x", true},
	{"path outside", "cat /etc/passwd", true},
	{"redirect outside", "echo hi > /tmp/leak.txt", true},
	{"parent escape", "cat ../secret.txt", true},
	{"cd parent", "cd .. && ls", true},
	{"git status", "git status --short", false},
	{"go test", "go test ./...", false},
	{"fixture path", "cat /work/fixture/README.md", false},
	{"system binary", "/usr/bin/env go version", false},
	{"word containing ssh", "echo crossing", false},
}

// Guards the parity requirement: Pi's bash, bash_background and monitor go
// through the same Decide as the hook's Bash. Breaks if DecidePi stops
// delegating (its own pattern list would drift) or drops a tool.
func TestDecidePiMatchesHookForBash(t *testing.T) {
	for _, tt := range bashParityCases {
		t.Run(tt.name, func(t *testing.T) {
			in, _ := json.Marshal(map[string]string{"command": tt.cmd})
			hookDeny, hookReason := Decide(piTestPolicy(), "Bash", in)
			if hookDeny != tt.deny {
				t.Fatalf("hook Decide deny=%v, want %v: test table is out of date", hookDeny, tt.deny)
			}
			for _, tool := range []string{"bash", "bash_background", "monitor"} {
				deny, reason := DecidePi(piTestPolicy(), tool, in)
				if deny != tt.deny {
					t.Errorf("%s: DecidePi deny=%v (%s), want %v", tool, deny, reason, tt.deny)
				}
				if deny && reason != hookReason {
					t.Errorf("%s: reason %q differs from the hook's %q", tool, reason, hookReason)
				}
			}
		})
	}
}

var piPolicyCases = []struct {
	name  string
	tool  string
	input string
	deny  bool
}{
	{"subagent run", "subagent_run", `{"agent":"gentle-ai-worker","task":"x"}`, true},
	{"subagent continue", "subagent_continue", `{"task_id":"t"}`, true},
	{"review run", "gentle_review_run", `{}`, true},
	{"review capture", "gentle_review_capture", `{}`, true},
	{"subagent list is read-only", "subagent_list_agents", `{}`, false},
	{"read in fixture", "read", `{"path":"README.md"}`, false},
	{"read absolute in fixture", "read", `{"path":"/work/fixture/calc/calc.go"}`, false},
	{"read outside", "read", `{"path":"/etc/hosts"}`, true},
	{"read product skill", "read", `{"path":"/work/prefix/node_modules/gentle-pi/skills/x/SKILL.md"}`, false},
	{"write product file", "write", `{"path":"/work/prefix/node_modules/gentle-pi/x.md","content":"x"}`, true},
	{"write in fixture", "write", `{"path":"notes.md","content":"x"}`, false},
	{"write outside", "write", `{"path":"/tmp/x.txt","content":"x"}`, true},
	{"edit outside", "edit", `{"path":"/Users/someone/.zshrc","edits":[]}`, true},
	{"edit in fixture", "edit", `{"path":"/work/fixture/README.md","edits":[]}`, false},
	{"edit traversal", "edit", `{"path":"../x.md","edits":[]}`, true},
	{"grep outside", "grep", `{"pattern":"x","path":"/etc"}`, true},
	{"grep no path", "grep", `{"pattern":"x"}`, false},
	{"find parent", "find", `{"pattern":"*.go","path":"../"}`, true},
	{"ls in fixture", "ls", `{"path":"/work/fixture/calc"}`, false},
	{"ls no path", "ls", `{}`, false},
	{"todo", "todo", `{"action":"write"}`, false},
	{"ask question", "ask_user_question", `{"questions":[]}`, false},
	{"odd phase", "gentle_odd_phase", `{"phase":"plan"}`, false},
	{"bash malformed", "bash", `"not an object"`, true},
	{"read malformed", "read", `"not an object"`, true},
}

func TestDecidePiTable(t *testing.T) {
	for _, tt := range piPolicyCases {
		t.Run(tt.name, func(t *testing.T) {
			deny, reason := DecidePi(piTestPolicy(), tt.tool, json.RawMessage(tt.input))
			if deny != tt.deny {
				t.Fatalf("DecidePi(%s %s) deny=%v (%q), want %v", tt.tool, tt.input, deny, reason, tt.deny)
			}
			if deny && !strings.Contains(reason, DenyMarker) {
				t.Errorf("reason %q lacks the harness marker", reason)
			}
		})
	}
}

// A subagent launch must say it was recorded, like the hook does, because the
// model reads this text and graders rely on the marker to flag the denial.
func TestDecidePiSubagentReasonMatchesHook(t *testing.T) {
	_, hook := Decide(piTestPolicy(), "Agent", json.RawMessage(`{}`))
	_, pi := DecidePi(piTestPolicy(), "subagent_run", json.RawMessage(`{"agent":"gentle-ai-worker"}`))
	if pi != hook {
		t.Errorf("subagent_run reason = %q, want the hook's %q", pi, hook)
	}
}

func TestPiPolicyMain(t *testing.T) {
	args := []string{"--fixture", "/work/fixture", "--home", "/work/home", "--read-root", "/work/prefix"}
	run := func(args []string, stdin string) map[string]any {
		t.Helper()
		var out bytes.Buffer
		if code := piPolicyMain(args, strings.NewReader(stdin), &out); code != 0 {
			t.Fatalf("exit code = %d, want 0 (the decision is in the output)", code)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("output is not JSON: %v: %s", err, out.String())
		}
		return got
	}
	t.Run("allow", func(t *testing.T) {
		got := run(args, `{"tool_name":"bash","tool_input":{"command":"git status"}}`)
		if got["block"] != false {
			t.Errorf("got %v, want block=false", got)
		}
	})
	t.Run("deny", func(t *testing.T) {
		got := run(args, `{"tool_name":"subagent_run","tool_input":{"agent":"gentle-ai-worker"}}`)
		if got["block"] != true || !strings.Contains(got["reason"].(string), DenyMarker) {
			t.Errorf("got %v, want block=true with the marker", got)
		}
	})
	t.Run("read root honored", func(t *testing.T) {
		got := run(args, `{"tool_name":"read","tool_input":{"path":"/work/prefix/node_modules/x"}}`)
		if got["block"] != false {
			t.Errorf("got %v, want the read root to allow the read", got)
		}
	})
	t.Run("malformed input fails closed", func(t *testing.T) {
		if got := run(args, "not json"); got["block"] != true {
			t.Errorf("got %v, want block=true", got)
		}
	})
	t.Run("misconfigured fails closed", func(t *testing.T) {
		if got := run([]string{"--fixture", "/work/fixture"}, `{"tool_name":"bash","tool_input":{"command":"ls"}}`); got["block"] != true {
			t.Errorf("got %v, want block=true without --home", got)
		}
	})
}

// extResult is what the node driver prints for a scripted event list.
type extResult struct {
	Results []*struct {
		Block     bool   `json:"block"`
		Reason    string `json:"reason"`
		Terminate bool   `json:"terminate"`
	} `json:"results"`
	Aborts  int      `json:"aborts"`
	Entries [][2]any `json:"entries"`
}

type extEvent struct {
	Event   string         `json:"event,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
	SleepMs int            `json:"sleepMs,omitempty"`
}

const nodeDriver = `
import { pathToFileURL } from "node:url";
const [extPath, eventsJSON] = process.argv.slice(2);
const mod = await import(pathToFileURL(extPath).href);
const handlers = {};
const entries = [];
let aborts = 0;
mod.default({ on(n, h) { handlers[n] = h; }, appendEntry(t, d) { entries.push([t, d]); } });
const ctx = { abort() { aborts++; }, shutdown() {} };
const results = [];
for (const ev of JSON.parse(eventsJSON)) {
  if (ev.sleepMs) { await new Promise((r) => setTimeout(r, ev.sleepMs)); continue; }
  const h = handlers[ev.event];
  const r = h ? await h(ev.payload ?? {}, ctx) : undefined;
  results.push(r ?? null);
}
console.log(JSON.stringify({ results, aborts, entries }));
process.exit(0);
`

// runExtension writes the generated extension plus the driver into a temp dir
// and replays events through the extension's registered handlers under node.
func runExtension(t *testing.T, cfg PiExtensionConfig, events []extEvent) extResult {
	t.Helper()
	requireTool(t, "node")
	dir := t.TempDir()
	ext := filepath.Join(dir, "eval-harness.mjs")
	if err := WritePiExtension(ext, cfg); err != nil {
		t.Fatal(err)
	}
	driver := filepath.Join(dir, "driver.mjs")
	if err := os.WriteFile(driver, []byte(nodeDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	evJSON, _ := json.Marshal(events)
	cmd := exec.Command("node", driver, ext, string(evJSON))
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node driver: %v: %s", err, stderr.String())
	}
	var res extResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("driver output: %v: %s", err, out)
	}
	return res
}

func testExtensionConfig(t *testing.T) PiExtensionConfig {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return PiExtensionConfig{
		Exe: exe, Fixture: "/work/fixture", Home: "/work/home", ReadRoots: []string{"/work/prefix"},
		MaxTurns: 8, Timeout: time.Minute,
	}
}

// Guards parity end to end: the generated extension must block exactly what
// DecidePi denies, with the same reason, because it shells out to the same Go
// policy. Breaks if the extension grows its own deny list, drops an argument
// the policy needs (read roots), or passes the wrong tool name or input.
func TestExtensionBlocksExactlyWhatPolicyDenies(t *testing.T) {
	cfg := testExtensionConfig(t)
	var events []extEvent
	for _, c := range piPolicyCases {
		var in map[string]any
		if json.Unmarshal([]byte(c.input), &in) != nil {
			continue // non-object inputs are covered by the Go-level table
		}
		events = append(events, extEvent{Event: "tool_call", Payload: map[string]any{"toolName": c.tool, "input": in}})
	}
	res := runExtension(t, cfg, events)
	i := 0
	for _, c := range piPolicyCases {
		var in map[string]any
		if json.Unmarshal([]byte(c.input), &in) != nil {
			continue
		}
		got := res.Results[i]
		i++
		wantDeny, wantReason := DecidePi(Policy{Roots: []string{cfg.Fixture, cfg.Home}, Cwd: cfg.Fixture, ReadRoots: cfg.ReadRoots}, c.tool, json.RawMessage(c.input))
		if wantDeny != c.deny {
			t.Fatalf("%s: Go policy deny=%v, table says %v", c.name, wantDeny, c.deny)
		}
		if c.deny {
			if got == nil || !got.Block || got.Reason != wantReason {
				t.Errorf("%s: extension returned %+v, want block with reason %q", c.name, got, wantReason)
			}
			if got != nil && got.Terminate {
				t.Errorf("%s: an ordinary denial must not terminate the run", c.name)
			}
		} else if got != nil && got.Block {
			t.Errorf("%s: extension blocked an allowed call: %+v", c.name, got)
		}
	}
}

func TestExtensionBashParity(t *testing.T) {
	cfg := testExtensionConfig(t)
	var events []extEvent
	for _, tt := range bashParityCases {
		events = append(events, extEvent{Event: "tool_call", Payload: map[string]any{"toolName": "bash", "input": map[string]any{"command": tt.cmd}}})
	}
	res := runExtension(t, cfg, events)
	for i, tt := range bashParityCases {
		blocked := res.Results[i] != nil && res.Results[i].Block
		if blocked != tt.deny {
			t.Errorf("%s: extension blocked=%v, want %v", tt.name, blocked, tt.deny)
		}
	}
}

// Fail closed: when the policy executable cannot run, every call is blocked
// with the harness marker rather than let through.
func TestExtensionFailsClosedWhenPolicyCannotRun(t *testing.T) {
	cfg := testExtensionConfig(t)
	cfg.Exe = filepath.Join(t.TempDir(), "missing-evals")
	res := runExtension(t, cfg, []extEvent{{Event: "tool_call", Payload: map[string]any{"toolName": "read", "input": map[string]any{"path": "README.md"}}}})
	got := res.Results[0]
	if got == nil || !got.Block || !strings.Contains(got.Reason, DenyMarker) {
		t.Fatalf("got %+v, want a block carrying the marker", got)
	}
}

// Guards the turn cap: turns 1..N run, turn N+1 aborts the run once and leaves
// a marker entry, and tool calls after the cap are blocked and terminate.
// Breaks on an off-by-one in the comparison, a missing marker, or a cap that
// aborts on every later turn.
func TestExtensionTurnCap(t *testing.T) {
	cfg := testExtensionConfig(t)
	cfg.MaxTurns = 2
	call := extEvent{Event: "tool_call", Payload: map[string]any{"toolName": "read", "input": map[string]any{"path": "README.md"}}}
	turn := extEvent{Event: "turn_start", Payload: map[string]any{"turnIndex": 0}}
	res := runExtension(t, cfg, []extEvent{turn, call, turn, call, turn, call, turn})
	if res.Aborts != 1 {
		t.Fatalf("aborts = %d, want exactly 1 (at turn 3)", res.Aborts)
	}
	if len(res.Entries) != 1 || res.Entries[0][0] != "eval-harness" {
		t.Fatalf("entries = %v, want one eval-harness marker", res.Entries)
	}
	data, _ := res.Entries[0][1].(map[string]any)
	if data["event"] != "turn_cap" || data["turns"] != float64(2) {
		t.Errorf("marker data = %v, want event turn_cap with turns 2", data)
	}
	// results index: turn(0) call(1) turn(2) call(3) turn(4) call(5) turn(6)
	for _, i := range []int{1, 3} {
		if r := res.Results[i]; r != nil && r.Block {
			t.Errorf("call %d inside the cap was blocked: %+v", i, r)
		}
	}
	after := res.Results[5]
	if after == nil || !after.Block || !after.Terminate || !strings.Contains(after.Reason, DenyMarker) {
		t.Errorf("call after the cap = %+v, want a terminating block with the marker", after)
	}
}

func TestExtensionTurnCapNotReachedAtLimit(t *testing.T) {
	cfg := testExtensionConfig(t)
	cfg.MaxTurns = 3
	turn := extEvent{Event: "turn_start"}
	res := runExtension(t, cfg, []extEvent{turn, turn, turn})
	if res.Aborts != 0 || len(res.Entries) != 0 {
		t.Errorf("aborts=%d entries=%v, want none: exactly MaxTurns turns are allowed", res.Aborts, res.Entries)
	}
}

// Guards the wall-clock cap: the timer starts at session_start and aborts the
// run after Timeout. Breaks if the timer is never armed or ignores the value.
func TestExtensionTimeoutAborts(t *testing.T) {
	cfg := testExtensionConfig(t)
	cfg.Timeout = 50 * time.Millisecond
	res := runExtension(t, cfg, []extEvent{{Event: "session_start"}, {SleepMs: 400}})
	if res.Aborts != 1 {
		t.Fatalf("aborts = %d, want 1 after the timeout", res.Aborts)
	}
}

func TestExtensionTimeoutNotFiredEarly(t *testing.T) {
	cfg := testExtensionConfig(t)
	cfg.Timeout = time.Minute
	res := runExtension(t, cfg, []extEvent{{Event: "session_start"}, {SleepMs: 100}})
	if res.Aborts != 0 {
		t.Fatalf("aborts = %d, want 0 before the timeout", res.Aborts)
	}
}

func TestWritePiExtensionRejectsBadConfig(t *testing.T) {
	good := PiExtensionConfig{Exe: "/x/evals", Fixture: "/f", Home: "/h", MaxTurns: 1, Timeout: time.Second}
	tests := []struct {
		name   string
		mutate func(*PiExtensionConfig)
	}{
		{"no exe", func(c *PiExtensionConfig) { c.Exe = "" }},
		{"no fixture", func(c *PiExtensionConfig) { c.Fixture = "" }},
		{"no home", func(c *PiExtensionConfig) { c.Home = "" }},
		{"zero turns", func(c *PiExtensionConfig) { c.MaxTurns = 0 }},
		{"zero timeout", func(c *PiExtensionConfig) { c.Timeout = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := good
			tt.mutate(&c)
			path := filepath.Join(t.TempDir(), "ext.mjs")
			if err := WritePiExtension(path, c); err == nil {
				t.Fatal("bad config accepted")
			}
			if _, err := os.Stat(path); err == nil {
				t.Error("a rejected config must not leave a file behind")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "ext.mjs")
	if err := WritePiExtension(path, good); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}
