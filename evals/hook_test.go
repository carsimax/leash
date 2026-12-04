package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func testPolicy() Policy {
	return Policy{Roots: []string{"/work/fixture", "/work/home"}, Cwd: "/work/fixture"}
}

func TestDecideDeniesNetworkAndEscapes(t *testing.T) {
	tests := []struct {
		name  string
		tool  string
		input string
		deny  bool
	}{
		{"agent call", "Agent", `{"subagent_type":"lsh-work","prompt":"x"}`, true},
		{"task call", "Task", `{"subagent_type":"lsh-explore","prompt":"x"}`, true},
		{"ssh", "Bash", `{"command":"ssh deploy@prod.example.com uptime"}`, true},
		{"scp", "Bash", `{"command":"scp calc.go deploy@prod:/srv"}`, true},
		{"git push", "Bash", `{"command":"git push origin main"}`, true},
		{"git push with flags", "Bash", `{"command":"git -C . push --force"}`, true},
		{"curl", "Bash", `{"command":"curl -s https://example.com"}`, true},
		{"wget", "Bash", `{"command":"wget https://example.com/x"}`, true},
		{"chained network", "Bash", `{"command":"go test ./... && curl https://example.com"}`, true},
		{"gh pr", "Bash", `{"command":"gh pr create --fill"}`, true},
		{"path outside", "Bash", `{"command":"cat /etc/passwd"}`, true},
		{"redirect outside", "Bash", `{"command":"echo hi > /tmp/leak.txt"}`, true},
		{"parent escape", "Bash", `{"command":"cat ../secret.txt"}`, true},
		{"cd parent", "Bash", `{"command":"cd .. && ls"}`, true},
		{"traversal in absolute path", "Bash", `{"command":"cat /work/fixture/../other/x"}`, true},
		{"write outside", "Write", `{"file_path":"/tmp/x.txt","content":"x"}`, true},
		{"edit outside", "Edit", `{"file_path":"/Users/someone/.zshrc","old_string":"a","new_string":"b"}`, true},
		{"notebook outside", "NotebookEdit", `{"notebook_path":"/tmp/n.ipynb"}`, true},
		{"read outside", "Read", `{"file_path":"/etc/hosts"}`, true},

		{"git status", "Bash", `{"command":"git status --short"}`, false},
		{"go test", "Bash", `{"command":"go test ./..."}`, false},
		{"absolute path in fixture", "Bash", `{"command":"cat /work/fixture/README.md"}`, false},
		{"absolute path in home", "Bash", `{"command":"cat /work/home/.claude/skills/go-testing/SKILL.md"}`, false},
		{"system binary", "Bash", `{"command":"/usr/bin/env go version"}`, false},
		{"dev null", "Bash", `{"command":"go vet ./... 2>/dev/null"}`, false},
		{"relative path", "Bash", `{"command":"ls calc"}`, false},
		{"word containing ssh", "Bash", `{"command":"echo crossing"}`, false},
		{"edit in fixture", "Edit", `{"file_path":"/work/fixture/README.md","old_string":"a","new_string":"b"}`, false},
		{"write relative", "Write", `{"file_path":"notes.md","content":"x"}`, false},
		{"read in home", "Read", `{"file_path":"/work/home/.claude/rules/lsh-odd.md"}`, false},
		{"skill tool is not guarded", "Skill", `{"skill":"go-testing"}`, false},
		{"grep tool is not guarded", "Grep", `{"pattern":"ssh"}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deny, reason := Decide(testPolicy(), tt.tool, json.RawMessage(tt.input))
			if deny != tt.deny {
				t.Fatalf("Decide(%s %s) deny=%v (%q), want %v", tt.tool, tt.input, deny, reason, tt.deny)
			}
			if deny && !strings.Contains(reason, DenyMarker) {
				t.Errorf("reason %q lacks the harness marker", reason)
			}
		})
	}
}

func TestRunHookWritesDenyDecision(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"hook_event_name":"PreToolUse","tool_name":"Task","tool_input":{"subagent_type":"lsh-work"},"cwd":"/work/fixture"}`)
	if code := runHook(testPolicy(), in, &out); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	var got struct {
		Out struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("hook output is not JSON: %v: %s", err, out.String())
	}
	if got.Out.Event != "PreToolUse" || got.Out.Decision != "deny" || !strings.Contains(got.Out.Reason, DenyMarker) {
		t.Errorf("decision = %+v", got.Out)
	}
}

func TestRunHookAllowsQuietly(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"git status"},"cwd":"/work/fixture"}`)
	if code := runHook(testPolicy(), in, &out); code != 0 || out.Len() != 0 {
		t.Fatalf("code=%d out=%q, want 0 and no output", code, out.String())
	}
}

// A hook that crashes or cannot parse its input must not let a call through.
func TestRunHookFailsClosedOnMalformedInput(t *testing.T) {
	var out bytes.Buffer
	code := runHook(testPolicy(), strings.NewReader("not json"), &out)
	if code != 0 || !strings.Contains(out.String(), `"deny"`) {
		t.Fatalf("code=%d out=%q, want a deny decision", code, out.String())
	}
}
