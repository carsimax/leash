package model

type AgentID string

const (
	AgentClaudeCode AgentID = "claude-code"
)

// SupportTier indicates how fully an agent supports the Gentleman AI ecosystem.
// All current agents receive the full SDD orchestrator, skill files, MCP config,
// and system prompt injection. The tier is kept as metadata for display purposes.
type SupportTier string

const (
	// TierFull — the agent receives all ecosystem features: SDD orchestrator,
	// skill files, MCP servers, system prompt, and sub-agent delegation.
	TierFull SupportTier = "full"
)

type ComponentID string

const (
	ComponentEngram     ComponentID = "engram"
	ComponentSDD        ComponentID = "sdd"
	ComponentSkills     ComponentID = "skills"
	ComponentPersona    ComponentID = "persona"
	ComponentPermission ComponentID = "permissions"
	// ComponentGGA and ComponentContext7 are retired: no longer installable, and
	// the IDs only let sync/install find state files that still list them and
	// clean up.
	ComponentGGA      ComponentID = "gga"
	ComponentContext7 ComponentID = "context7"
)

type UninstallMode string

const (
	UninstallModePartial      UninstallMode = "partial"
	UninstallModeFull         UninstallMode = "full"
	UninstallModeFullRemove   UninstallMode = "full-remove"
	UninstallModeCleanInstall UninstallMode = "clean-install"
)

type EngramUninstallScope string

const (
	EngramUninstallScopeGlobal  EngramUninstallScope = "global"
	EngramUninstallScopeProject EngramUninstallScope = "project"
)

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

// PersonaID names the managed persona. Neutral is the only one installed;
// persisted legacy values ("gentleman", "custom") normalize to it.
type PersonaID string

const PersonaNeutral PersonaID = "neutral"

// SystemPromptStrategy defines how an agent's system prompt file is managed.
type SystemPromptStrategy int

const (
	// StrategyMarkdownSections uses <!-- lsh:ID --> markers to inject sections
	// into an existing file without clobbering user content (Claude Code CLAUDE.md).
	StrategyMarkdownSections SystemPromptStrategy = iota
)

// MCPStrategy defines how MCP server configs are written for an agent.
type MCPStrategy int

const (
	// StrategySeparateMCPFiles writes one JSON file per server in a dedicated directory
	// (e.g., ~/.claude/mcp/context7.json).
	StrategySeparateMCPFiles MCPStrategy = iota
)

// PresetID names the install preset recorded in state.json. Full is the only
// one installed ("Dev Stack + Permissions").
type PresetID string

const PresetFullGentleman PresetID = "full-gentleman"

type SDDModeID string

const (
	SDDModeSingle SDDModeID = "single"
	SDDModeMulti  SDDModeID = "multi"
)

type CommunityToolID string

const (
	CommunityToolCodeGraph CommunityToolID = "codegraph"
)
