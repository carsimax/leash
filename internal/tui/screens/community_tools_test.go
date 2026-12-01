package screens

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestRenderCommunityToolsShowsCodeGraph(t *testing.T) {
	out := RenderCommunityTools([]model.CommunityToolID{model.CommunityToolCodeGraph}, 0, nil, false, nil)
	for _, want := range []string{"Community Tools", "[x] CodeGraph", "View repo: https://github.com/colbymchenry/codegraph", "Continue", "Back"} {
		if !strings.Contains(out, want) {
			t.Fatalf("RenderCommunityTools missing %q; output:\n%s", want, out)
		}
	}
}

func TestRenderCommunityToolsShowsStatusLoadingAndAgentState(t *testing.T) {
	loading := RenderCommunityTools(nil, 0, nil, true, nil)
	if !strings.Contains(loading, "Detecting installed tool and agent wiring") {
		t.Fatalf("loading output missing detection text:\n%s", loading)
	}

	status := communitytool.Status{
		Tool: model.CommunityToolCodeGraph,
		CLI:  communitytool.AvailabilityAvailable,
		Agents: []communitytool.AgentStatus{
			{Agent: model.AgentClaudeCode, Name: "Claude Code", Detected: true, Configured: true, Status: communitytool.AgentStatusConfigured, Path: "/tmp/.claude/mcp/codegraph.json"},
			{Agent: model.AgentGeminiCLI, Name: "Gemini CLI", Detected: true, Configured: false, Status: communitytool.AgentStatusMissing, Path: "/tmp/.gemini"},
		},
	}
	out := RenderCommunityTools(nil, 0, []communitytool.Status{status}, false, nil)
	for _, want := range []string{"CodeGraph CLI: available", "Agent wiring: 2 detected • 1 configured • 1 missing", "Claude Code: configured", "Gemini CLI: missing"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q; output:\n%s", want, out)
		}
	}
}

func TestRenderCommunityToolResultShowsPartialContextOnError(t *testing.T) {
	result := communitytool.Result{
		Tool: model.CommunityToolCodeGraph,
		StatusAfter: &communitytool.Status{
			Tool: model.CommunityToolCodeGraph,
			CLI:  communitytool.AvailabilityMissing,
			Agents: []communitytool.AgentStatus{
				{Agent: model.AgentGeminiCLI, Name: "Gemini CLI", Detected: true, Configured: false, Status: communitytool.AgentStatusMissing},
			},
		},
	}
	out := RenderCommunityToolResult([]communitytool.Result{result}, assertErr("validation failed"))
	for _, want := range []string{"Community tool setup failed", "validation failed", "CodeGraph: CLI missing", "Gemini CLI: missing"} {
		if !strings.Contains(out, want) {
			t.Fatalf("result output missing %q; output:\n%s", want, out)
		}
	}
}

func TestCommunityToolScreensShowPendingSeparately(t *testing.T) {
	status := communitytool.Status{
		Tool: model.CommunityToolCodeGraph,
		CLI:  communitytool.AvailabilityAvailable,
		Agents: []communitytool.AgentStatus{
			{Agent: model.AgentCursor, Name: "Cursor", Detected: true, Status: "pending"},
			{Agent: model.AgentClaudeCode, Name: "Claude Code", Detected: true, Configured: true, Status: communitytool.AgentStatusConfigured},
			{Agent: model.AgentGeminiCLI, Name: "Gemini CLI", Detected: true, Status: communitytool.AgentStatusMissing},
		},
	}
	for name, out := range map[string]string{
		"selection": RenderCommunityTools(nil, 0, []communitytool.Status{status}, false, nil),
		"result":    RenderCommunityToolResult([]communitytool.Result{{Tool: status.Tool, StatusAfter: &status}}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			for _, want := range []string{"1 configured • 1 missing • 1 pending", "Cursor: pending", "Claude Code: configured", "Gemini CLI: missing"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q; output:\n%s", want, out)
				}
			}
			if strings.Contains(out, "Cursor: missing") || strings.Contains(out, "Cursor: configured") {
				t.Fatalf("pending Cursor mislabeled:\n%s", out)
			}
		})
	}
	out := RenderCommunityToolInstalling([]model.CommunityToolID{status.Tool}, "*", []communitytool.Status{status})
	if !strings.Contains(out, "1 configured, 1 missing detected agent wiring, 1 pending") {
		t.Fatalf("installing counts omit pending:\n%s", out)
	}
}

type assertErr string

func (e assertErr) Error() string { return string(e) }
