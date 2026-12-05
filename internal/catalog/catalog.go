// Package catalog is the static registry of what lsh can install: the
// supported agents, the selectable components and the bundled skills.
//
// The tables are built inside functions and returned as arrays, so the
// package holds no mutable state and every caller receives its own copy.
// The declared order is observable (TUI lists, golden files) and is kept as
// is. The only import is internal/model, which keeps the package cycle-free.
package catalog

import "github.com/gentleman-programming/gentle-ai/v5/internal/model"

// Agent is a supported agent runtime.
type Agent struct {
	ID         model.AgentID
	Name       string
	Tier       model.SupportTier
	ConfigPath string // display form with a literal tilde; never expanded
}

// Component is a selectable install unit.
type Component struct {
	ID          model.ComponentID
	Name        string
	Description string
}

// Skill is a bundled skill that may be selected for installation.
type Skill struct {
	ID       model.SkillID
	Name     string
	Category string
	Priority string
}

// AllAgents returns the supported agents in display order. The slice is the
// caller's to modify.
func AllAgents() []Agent {
	agents := agentTable()
	return agents[:]
}

// IsSupportedAgent reports whether agent is exactly the ID of a supported
// agent.
func IsSupportedAgent(agent model.AgentID) bool {
	for _, known := range agentTable() {
		if known.ID == agent {
			return true
		}
	}
	return false
}

// MVPComponents returns the selectable components in display order. The
// slice is the caller's to modify.
func MVPComponents() []Component {
	components := [...]Component{
		{ID: model.ComponentEngram, Name: "Engram", Description: "Persistent cross-session memory"},
		{ID: model.ComponentSkills, Name: "Skills", Description: "Curated coding skill library"},
		{ID: model.ComponentPersona, Name: "Persona", Description: "Managed agent behavior and conversation tone"},
		{ID: model.ComponentPermission, Name: "Permissions", Description: "Security-first defaults and guardrails"},
	}
	return components[:]
}

// MVPSkills returns the allowlist of bundled skills in display order. The
// slice is the caller's to modify.
func MVPSkills() []Skill {
	const (
		sdd      = "sdd"
		testing  = "testing"
		workflow = "workflow"
	)
	skills := [...]Skill{
		skill(model.SkillSDDInit, sdd),
		skill(model.SkillSDDApply, sdd),
		skill(model.SkillSDDVerify, sdd),
		skill(model.SkillSDDExplore, sdd),
		skill(model.SkillSDDResearch, sdd),
		skill(model.SkillSDDPropose, sdd),
		skill(model.SkillSDDSpec, sdd),
		skill(model.SkillSDDDesign, sdd),
		skill(model.SkillSDDTasks, sdd),
		skill(model.SkillSDDArchive, sdd),
		skill(model.SkillSDDOnboard, sdd),
		skill(model.SkillGoTesting, testing),
		skill(model.SkillLshBench, testing),
		skill(model.SkillCreator, workflow),
		skill(model.SkillImprover, workflow),
		skill(model.SkillDebugging, workflow),
		skill(model.SkillDiagnose, workflow),
		skill(model.SkillJudgmentDay, workflow),
		skill(model.SkillSkillRegistry, workflow),
		skill(model.SkillChainedPR, workflow),
		skill(model.SkillCognitiveDoc, workflow),
		skill(model.SkillWorkUnitCommits, workflow),
		skill(model.SkillRDDDefectWorkflow, workflow),
		skill(model.SkillTUIDesign, workflow),
	}
	return skills[:]
}

// agentTable is the single source for AllAgents and IsSupportedAgent. It is
// returned by value so a membership check allocates nothing.
func agentTable() [1]Agent {
	return [...]Agent{
		{ID: model.AgentClaudeCode, Name: "Claude Code", Tier: model.TierFull, ConfigPath: "~/.claude"},
	}
}

// skill builds an entry whose name is its ID, so the two cannot drift apart.
// Every bundled skill currently has priority p0.
func skill(id model.SkillID, category string) Skill {
	return Skill{ID: id, Name: string(id), Category: category, Priority: "p0"}
}
