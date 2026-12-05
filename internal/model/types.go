// Package model is the installer's shared vocabulary: identifiers, the
// selection of what a run manages, plan values and the Claude model rules.
//
// It is imported by almost every other package, so production files here
// import the standard library only.
package model

// The string values below are persisted in state files, used as CLI flag
// values and as directory names. They must not change.

// AgentID identifies a supported agent runtime.
type AgentID string

const AgentClaudeCode AgentID = "claude-code"

// SupportTier says how completely an agent is supported.
type SupportTier string

const TierFull SupportTier = "full"

// ComponentID identifies an installable component.
type ComponentID string

const (
	ComponentEngram     ComponentID = "engram"
	ComponentSDD        ComponentID = "sdd"
	ComponentSkills     ComponentID = "skills"
	ComponentPersona    ComponentID = "persona"
	ComponentPermission ComponentID = "permissions"

	// Retired components, kept so that old persisted state is recognised.
	ComponentGGA      ComponentID = "gga"
	ComponentContext7 ComponentID = "context7"
)

// UninstallMode selects how much an uninstall removes.
type UninstallMode string

const (
	UninstallModePartial      UninstallMode = "partial"
	UninstallModeFull         UninstallMode = "full"
	UninstallModeFullRemove   UninstallMode = "full-remove"
	UninstallModeCleanInstall UninstallMode = "clean-install"
)

// EngramUninstallScope selects which Engram data an uninstall covers.
type EngramUninstallScope string

const (
	EngramUninstallScopeGlobal  EngramUninstallScope = "global"
	EngramUninstallScopeProject EngramUninstallScope = "project"
)

// SkillID identifies a skill; its value is the installed directory name.
type SkillID string

const (
	SkillSDDInit           SkillID = "sdd-init"
	SkillSDDApply          SkillID = "sdd-apply"
	SkillSDDVerify         SkillID = "sdd-verify"
	SkillSDDExplore        SkillID = "sdd-explore"
	SkillSDDResearch       SkillID = "sdd-research"
	SkillSDDPropose        SkillID = "sdd-propose"
	SkillSDDSpec           SkillID = "sdd-spec"
	SkillSDDDesign         SkillID = "sdd-design"
	SkillSDDTasks          SkillID = "sdd-tasks"
	SkillSDDArchive        SkillID = "sdd-archive"
	SkillSDDOnboard        SkillID = "sdd-onboard"
	SkillGoTesting         SkillID = "go-testing"
	SkillCreator           SkillID = "skill-creator"
	SkillImprover          SkillID = "skill-improver"
	SkillJudgmentDay       SkillID = "lsh-judgment"
	SkillSkillRegistry     SkillID = "skill-registry"
	SkillChainedPR         SkillID = "chained-pr"
	SkillCognitiveDoc      SkillID = "cognitive-doc-design"
	SkillWorkUnitCommits   SkillID = "work-unit-commits"
	SkillRDDDefectWorkflow SkillID = "lsh-review-defect-workflow"
	SkillLshBench          SkillID = "lsh-bench"
	SkillTUIDesign         SkillID = "tui-design"
	SkillDebugging         SkillID = "lsh-debugging"
	SkillDiagnose          SkillID = "lsh-diagnose"
)

// PersonaID identifies a persona. Only the neutral persona is installed.
type PersonaID string

const PersonaNeutral PersonaID = "neutral"

// SystemPromptStrategy says how guidance reaches an agent's prompt file.
type SystemPromptStrategy int

// StrategyMarkdownSections merges marker-delimited sections into the file.
const StrategyMarkdownSections SystemPromptStrategy = 0

// MCPStrategy says how MCP servers are configured for an agent.
type MCPStrategy int

// StrategySeparateMCPFiles writes one MCP JSON file per server.
const StrategySeparateMCPFiles MCPStrategy = 0

// PresetID identifies an install preset. There is only one.
type PresetID string

const PresetFullGentleman PresetID = "full-gentleman"

// SDDModeID selects the orchestration mode.
type SDDModeID string

const (
	SDDModeSingle SDDModeID = "single"
	SDDModeMulti  SDDModeID = "multi"
)

// CommunityToolID identifies an optional community tool.
type CommunityToolID string

const CommunityToolCodeGraph CommunityToolID = "codegraph"
