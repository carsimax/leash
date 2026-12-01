package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Workspace sync never delivers routing guidance to Claude Code, so the
// v3.7.0 SDD block in its project prompt file is retired there,
// and nothing at home is touched.
func TestRunSyncWorkspaceRetiresSDDBlockFromProjectPrompts(t *testing.T) {
	home := t.TempDir()
	setSyncTestHome(t, home)
	workspace := t.TempDir()
	mustWriteFile(t, filepath.Join(workspace, ".git", "HEAD"), []byte("ref: refs/heads/main\n"))
	block := "<!-- gentle-ai:sdd-orchestrator -->\n## SDD Orchestrator\n<!-- /gentle-ai:sdd-orchestrator -->\n"
	prompts := map[string]string{
		filepath.Join(workspace, ".claude", "CLAUDE.md"): "# Project rules\n",
	}
	for path, user := range prompts {
		mustWriteFile(t, path, []byte(user+"\n"+block))
	}
	homePrompt := filepath.Join(home, ".claude", "CLAUDE.md")
	mustWriteFile(t, homePrompt, []byte(block))
	t.Chdir(workspace)

	agents := string(model.AgentClaudeCode)
	result, err := RunSync([]string{"--agents", agents, "--scope", "workspace"})
	if err != nil {
		t.Fatalf("workspace RunSync() error = %v", err)
	}
	for path, user := range prompts {
		// The persona component also manages its own section here.
		if got, _ := os.ReadFile(path); !strings.HasPrefix(string(got), user) || strings.Contains(string(got), "sdd-orchestrator") || strings.Contains(string(got), "SDD Orchestrator") {
			t.Errorf("%s = %q, want %q without the SDD block", path, got, user)
		}
		if !slices.Contains(result.ChangedFiles, path) {
			t.Errorf("workspace sync did not report %s", path)
		}
	}
	if got, _ := os.ReadFile(homePrompt); string(got) != block {
		t.Errorf("workspace sync touched the home prompt: %q", got)
	}
}

// Claude Code's lazy SDD workflow is proven by replaying each release's
// writer: sync removes a release render and snapshots it, and keeps and
// reports a copy with custom model assignments.
func TestRunSyncRetiresReplayedClaudeSDDWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content []byte
		owned   bool
	}{
		{"release render", releasedSDDAsset(t, "v3.7.0", "claude-sdd-orchestrator-workflow.md"), true},
		{"custom assignments", []byte(strings.Replace(string(releasedSDDAsset(t, "v2.0.0", "claude-sdd-orchestrator-workflow-performance.md")), "| sdd-explore | sonnet |", "| sdd-explore | haiku |", 1)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			setSyncTestHome(t, home)
			workflow := filepath.Join(home, ".claude", "skills", "_shared", "sdd-orchestrator-workflow.md")
			mustWriteFile(t, workflow, tc.content)

			result, err := RunSync([]string{"--agents", string(model.AgentClaudeCode)})
			if err != nil {
				t.Fatalf("RunSync() error = %v", err)
			}
			if _, ok := backupManifestEntries(t, home)[workflow]; !ok {
				t.Error("sync snapshot omitted the Claude SDD workflow")
			}
			_, statErr := os.Lstat(workflow)
			if tc.owned {
				if !os.IsNotExist(statErr) || !slices.Contains(result.ChangedFiles, workflow) {
					t.Fatalf("release render not retired: %v, changed %v", statErr, result.ChangedFiles)
				}
				return
			}
			if got, err := os.ReadFile(workflow); err != nil || string(got) != string(tc.content) {
				t.Fatalf("sync changed the user's workflow: %v", err)
			}
			if !slices.ContainsFunc(result.ManualActions, func(action string) bool {
				return strings.Contains(action, workflow) && strings.Contains(action, "move or delete it")
			}) {
				t.Errorf("preserved workflow not reported: %v", result.ManualActions)
			}
		})
	}
}
