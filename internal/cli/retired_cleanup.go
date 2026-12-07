package cli

import (
	"os"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// Step IDs of the one-shot cleanups of retired components.
const (
	retiredGGAStepID        = "cleanup:retired:gga"
	retiredContext7StepID   = "cleanup:retired:context7"
	retiredEngramRuleStepID = "cleanup:retired:engram-rule"
)

// retiredCleanupLines are the dry-run lines of the cleanup steps, by step ID.
var retiredCleanupLines = map[string]string{
	retiredGGAStepID:        "Retired cleanup: gga (removes the files leash managed for it, once; step cleanup:retired:gga)",
	retiredContext7StepID:   "Retired cleanup: context7 (removes the MCP entry leash installed in ~/.claude.json, once; step cleanup:retired:context7)",
	retiredEngramRuleStepID: "Retired cleanup: engram rule (removes ~/.claude/rules/lsh-engram.md while engram is not configured; step cleanup:retired:engram-rule)",
}

// retiredGGAListed reports whether the state still lists the retired gga
// component, which schedules its cleanup.
func retiredGGAListed(persisted state.InstallState) bool {
	return persisted.ListsComponent(model.ComponentGGA)
}

// retiredContext7Listed is retiredGGAListed for context7.
func retiredContext7Listed(persisted state.InstallState) bool {
	return persisted.ListsComponent(model.ComponentContext7)
}

// staleEngramRule reports whether a global run without Engram for Claude
// Code should remove the Engram rule left behind while Engram itself is no
// longer configured.
func staleEngramRule(homeDir string, scope InstallScope, components []model.ComponentID, agentIDs []model.AgentID) bool {
	if scope != ScopeGlobal || slices.Contains(components, model.ComponentEngram) || !containsAgent(agentIDs, model.AgentClaudeCode) {
		return false
	}
	if _, err := os.Stat(claude.RulePath(homeDir, claude.RuleEngram)); err != nil {
		return false
	}
	return !engram.ClaudeEngramConfigured(homeDir)
}

// retiredGGACleanupStep removes the files lsh managed for gga.
type retiredGGACleanupStep struct {
	homeDir      string
	changedFiles *[]string
}

func (s retiredGGACleanupStep) ID() string { return retiredGGAStepID }

func (s retiredGGACleanupStep) Run() error {
	removed, err := retired.RemoveGGA(s.homeDir)
	syncRecordChangedFiles(s.changedFiles, removed...)
	return err
}

// retiredContext7CleanupStep removes the context7 MCP entry lsh installed.
type retiredContext7CleanupStep struct {
	homeDir      string
	changedFiles *[]string
}

func (s retiredContext7CleanupStep) ID() string { return retiredContext7StepID }

func (s retiredContext7CleanupStep) Run() error {
	removed, err := retired.RemoveContext7(s.homeDir)
	syncRecordChangedFiles(s.changedFiles, removed...)
	return err
}

// retiredEngramRuleCleanupStep removes the stale Claude Code Engram rule.
type retiredEngramRuleCleanupStep struct {
	homeDir      string
	changedFiles *[]string
}

func (s retiredEngramRuleCleanupStep) ID() string { return retiredEngramRuleStepID }

func (s retiredEngramRuleCleanupStep) Run() error {
	removed, err := claude.RemoveRule(s.homeDir, claude.RuleEngram)
	if removed {
		syncRecordChangedFiles(s.changedFiles, claude.RulePath(s.homeDir, claude.RuleEngram))
	}
	return err
}

// syncRecordChangedFiles appends paths to an optional accumulator.
func syncRecordChangedFiles(changedFiles *[]string, paths ...string) {
	if changedFiles == nil || len(paths) == 0 {
		return
	}
	*changedFiles = append(*changedFiles, paths...)
}

// renderRetiredCleanup writes one line per retired-cleanup step of the plan,
// in plan order.
func renderRetiredCleanup(b *strings.Builder, plan pipeline.StagePlan) {
	for _, step := range plan.Apply {
		if line, ok := retiredCleanupLines[step.ID()]; ok {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
}
