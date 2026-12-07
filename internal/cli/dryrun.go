package cli

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// RenderDryRun renders the install preview. The text has no trailing newline.
func RenderDryRun(result InstallResult) string {
	var b strings.Builder
	b.WriteString("AI Gentle Stack dry-run\n")
	b.WriteString("=====================\n")
	fmt.Fprintf(&b, "Agents: %s\n", joinAgentIDs(result.Resolved.Agents))
	fmt.Fprintf(&b, "Unsupported agents: %s\n", joinAgentIDs(result.Resolved.UnsupportedAgents))
	fmt.Fprintf(&b, "Persona: %s\n", result.Selection.Persona)
	fmt.Fprintf(&b, "Preset: %s\n", result.Selection.Preset)
	fmt.Fprintf(&b, "Components order: %s\n", joinComponentIDs(result.Resolved.OrderedComponents))
	fmt.Fprintf(&b, "Auto-added dependencies: %s\n", joinComponentIDs(result.Resolved.AddedDependencies))
	fmt.Fprintf(&b, "Platform decision: %s\n", formatPlatformDecision(result.Review.PlatformDecision))
	fmt.Fprintf(&b, "Prepare steps: %d\n", len(result.Plan.Prepare))
	fmt.Fprintf(&b, "Apply steps: %d", len(result.Plan.Apply))
	writeRetiredCleanupLines(&b, result.Plan)
	if len(result.Dependencies.Dependencies) > 0 {
		b.WriteString("\n\n")
		b.WriteString(system.RenderDependencyReport(result.Dependencies))
	}
	return b.String()
}

// writeRetiredCleanupLines appends the retired-cleanup lines of plan, each on
// its own line after the text written so far, whatever line ending the
// renderer itself uses.
func writeRetiredCleanupLines(b *strings.Builder, plan pipeline.StagePlan) {
	var cleanup strings.Builder
	renderRetiredCleanup(&cleanup, plan)
	for _, line := range strings.Split(cleanup.String(), "\n") {
		if line != "" {
			b.WriteString("\n")
			b.WriteString(line)
		}
	}
}

// RenderInstallManualActions renders the warnings and the manual actions of
// an install, or nothing when it has neither.
func RenderInstallManualActions(result InstallResult) string {
	var b strings.Builder
	writeBulletSection(&b, "Warnings:", result.Warnings)
	writeBulletSection(&b, "Manual actions required:", result.ManualActions)
	return b.String()
}

func writeBulletSection(b *strings.Builder, heading string, items []string) {
	if len(items) == 0 {
		return
	}
	b.WriteString("\n" + heading + "\n")
	for _, item := range items {
		b.WriteString("- " + item + "\n")
	}
}

// formatPlatformDecision renders the platform line of the preview.
func formatPlatformDecision(decision planner.PlatformDecision) string {
	osName := strings.TrimSpace(decision.OS)
	if osName == "" {
		osName = "unknown"
	}
	status := "unsupported"
	if decision.Supported {
		status = "supported"
	}
	return fmt.Sprintf("os=%s distro=n/a package-manager=n/a status=%s", osName, status)
}

func joinAgentIDs(ids []model.AgentID) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(agentIDsToStrings(ids), ",")
}

func joinComponentIDs(ids []model.ComponentID) string {
	if len(ids) == 0 {
		return "none"
	}
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, string(id))
	}
	return strings.Join(values, ",")
}

// buildStagePlan is the preview plan of a dry run: no-op steps named after
// what the real run would do.
func buildStagePlan(selection model.Selection, resolved planner.ResolvedPlan) pipeline.StagePlan {
	var plan pipeline.StagePlan
	if len(selection.Agents) > 0 || len(resolved.OrderedComponents) > 0 {
		plan.Prepare = []pipeline.Step{
			noopStep{id: "prepare:system-check"},
			noopStep{id: "prepare:check-dependencies"},
		}
	}
	for _, agent := range resolved.Agents {
		plan.Apply = append(plan.Apply, noopStep{id: "agent:" + string(agent)})
	}
	for _, component := range resolved.OrderedComponents {
		plan.Apply = append(plan.Apply, noopStep{id: "component:" + string(component)})
	}
	return plan
}

// noopStep is a pipeline step that does nothing.
type noopStep struct {
	id string
}

func (s noopStep) ID() string { return s.id }
func (s noopStep) Run() error { return nil }
