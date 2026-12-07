package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// postApplyVerificationInput is what the post-install verification checks.
type postApplyVerificationInput struct {
	HomeDir      string
	WorkspaceDir string
	Scope        InstallScope
	Selection    model.Selection
	Resolved     planner.ResolvedPlan
	State        *runtimeState
}

// runPostApplyVerification checks that every declared component file exists
// and, with Engram, that its binary answers.
func runPostApplyVerification(input postApplyVerificationInput) verify.Report {
	adapters := resolveAdapters(input.Resolved.Agents)
	seen := map[string]bool{}
	var checks []verify.Check
	for _, component := range input.Resolved.OrderedComponents {
		if component == model.ComponentEngram && !input.Selection.HasComponent(model.ComponentEngram) && input.State.engramInstallFailed() {
			continue
		}
		for _, path := range componentPathsWithWorkspaceScoped(input.HomeDir, input.WorkspaceDir, input.Scope, input.Selection, adapters, component) {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			checks = append(checks, requiredFileCheck(path))
		}
	}
	if containsComponent(input.Resolved.OrderedComponents, model.ComponentEngram) {
		checks = append(checks, engramHealthChecks(input.State, input.Resolved.Agents)...)
	}
	return verify.BuildReport(verify.RunChecks(context.Background(), checks))
}

func requiredFileCheck(path string) verify.Check {
	return verify.Check{
		ID:          "verify:file:" + path,
		Description: "required file exists",
		Run: func(context.Context) error {
			_, err := os.Stat(path)
			return err
		},
	}
}

// runnableAgentCommands maps agents to the command that starts them.
var runnableAgentCommands = map[model.AgentID]string{
	model.AgentClaudeCode: "claude",
}

// withPostInstallNotes replaces the generic final notes with ones that name
// the commands to run, then adds the go-install PATH note.
func withPostInstallNotes(report verify.Report, resolved planner.ResolvedPlan) verify.Report {
	if report.Ready && report.FinalNote == verify.ReadyMessage {
		var commands []string
		for _, agent := range resolved.Agents {
			if command, ok := runnableAgentCommands[agent]; ok {
				commands = append(commands, command)
			}
		}
		report.FinalNote = verify.ReadyMessageForCommands(commands)
	}
	if !report.Ready && report.FinalNote == verify.VerificationIssuesMessage && len(resolved.Agents) > 0 {
		retry := "lsh install --agent " + strings.Join(agentIDsToStrings(resolved.Agents), ",")
		report.FinalNote = verify.VerificationIssuesMessageForCommand(retry)
	}
	return withGoInstallPathNote(report, resolved)
}

// withGoInstallPathNote tells the user to put the go-install bin directory
// on PATH when Engram is in the plan and that directory is not on it.
func withGoInstallPathNote(report verify.Report, resolved planner.ResolvedPlan) verify.Report {
	if !containsComponent(resolved.OrderedComponents, model.ComponentEngram) {
		return report
	}
	dir := goInstallBinDir()
	if isInPATH(dir) {
		return report
	}
	report.FinalNote += fmt.Sprintf("\n\nThe engram binary was installed to %s via `go install`.\nAdd it to your PATH: %s", dir, engramPathGuidance(os.Getenv("SHELL")))
	return report
}
