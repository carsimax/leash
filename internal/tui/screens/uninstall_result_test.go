package screens

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestRenderUninstallResultIncludesManualCleanup(t *testing.T) {
	out := RenderUninstallResult(componentuninstall.Result{
		RemovedDirectories: []string{"/tmp/skills"},
		ManualActions: []string{
			"Remove manually if no longer needed: /tmp/skills (directory still contains non-managed files)",
		},
	}, nil, "", model.EngramUninstallScopeGlobal, false, nil, nil)

	if !strings.Contains(out, "Manual cleanup required") {
		t.Fatalf("RenderUninstallResult() should include manual cleanup heading; got:\n%s", out)
	}
	if !strings.Contains(out, "/tmp/skills") {
		t.Fatalf("RenderUninstallResult() should include manual cleanup item; got:\n%s", out)
	}
}

func TestRenderUninstallResultFailureShowsManualActions(t *testing.T) {
	const action = "Inspect /home/u/.claude/CLAUDE.md and /home/u/.claude/gentle-ai/orchestrator before rerunning the uninstall"
	for _, actions := range [][]string{{action}, nil} {
		result := componentuninstall.Result{FailedAgents: []model.AgentID{model.AgentClaudeCode}, ManualActions: actions}
		result.Manifest.ID = "backup-test"
		out := RenderUninstallResult(result, errors.New("retire Claude orchestrator modules"), "", "", false, nil, nil)
		for _, want := range []string{"✗ Uninstall failed", "retire Claude orchestrator modules", "Backup created before failure", "backup-test"} {
			if !strings.Contains(out, want) {
				t.Fatalf("RenderUninstallResult() missing %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "Manual cleanup required") != (actions != nil) || strings.Contains(out, action) != (actions != nil) {
			t.Fatalf("RenderUninstallResult() manual actions %v rendered incorrectly:\n%s", actions, out)
		}
	}
}

func TestRenderUninstallConfirmIncludesEngramProjectScopeDetails(t *testing.T) {
	out := RenderUninstallConfirm(
		model.UninstallModePartial,
		[]model.AgentID{model.AgentClaudeCode},
		[]model.ComponentID{model.ComponentEngram},
		model.EngramUninstallScopeProject,
		true,
		0,
		false,
		0,
	)

	if !strings.Contains(out, "Engram cleanup scope") {
		t.Fatalf("RenderUninstallConfirm() should include Engram cleanup scope heading; got:\n%s", out)
	}
	if !strings.Contains(out, "Project-only") {
		t.Fatalf("RenderUninstallConfirm() should include project-only scope label; got:\n%s", out)
	}
	if !strings.Contains(out, ".engram/") {
		t.Fatalf("RenderUninstallConfirm() should mention .engram project data removal; got:\n%s", out)
	}
}

func TestRenderUninstallResultCompleteAndFailureStatus(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(fmt.Sprintf("failed=%t", failed), func(t *testing.T) {
			result := componentuninstall.Result{}
			result.Manifest.ID = "backup-test"
			var err error
			if failed {
				err = errors.New("cleanup failed")
			}
			out := RenderUninstallResult(result, err, "", "", false, nil, nil)
			if strings.Contains(out, "✓ Uninstall complete") != !failed {
				t.Fatalf("incorrect completion status:\n%s", out)
			}
			if failed && (!strings.Contains(out, "✗ Uninstall failed") || !strings.Contains(out, "cleanup failed") || !strings.Contains(out, "Backup created before failure")) {
				t.Fatalf("missing failure details:\n%s", out)
			}
		})
	}
}

func TestRenderUninstallResultIncludesEngramScopeSummary(t *testing.T) {
	out := RenderUninstallResult(componentuninstall.Result{
		RemovedDirectories: []string{"/tmp/workspace/.engram"},
	}, nil, model.UninstallModePartial, model.EngramUninstallScopeProject, true, nil, nil)

	if !strings.Contains(out, "Engram scope: Project-only") {
		t.Fatalf("RenderUninstallResult() should include Engram project scope summary; got:\n%s", out)
	}
}
