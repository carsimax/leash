package model

import "slices"

// Selection describes what one install or sync run manages.
type Selection struct {
	Agents     []AgentID
	Components []ComponentID
	Skills     []SkillID
	Persona    PersonaID
	Preset     PresetID
	SDDMode    SDDModeID
	StrictTDD  bool
	// ClaudeModelAssignments maps a role to a model only (historical form).
	ClaudeModelAssignments map[string]ClaudeModelAlias
	// ClaudePhaseAssignments maps a role to a model and an effort.
	ClaudePhaseAssignments map[string]ClaudePhaseAssignment
	CommunityTools         []CommunityToolID
}

func (s Selection) HasCommunityTool(tool CommunityToolID) bool {
	return slices.Contains(s.CommunityTools, tool)
}

func (s Selection) HasAgent(agent AgentID) bool {
	return slices.Contains(s.Agents, agent)
}

func (s Selection) HasComponent(component ComponentID) bool {
	return slices.Contains(s.Components, component)
}

// EnsureComponent appends component unless it is already selected.
func (s *Selection) EnsureComponent(component ComponentID) {
	if !s.HasComponent(component) {
		s.Components = append(s.Components, component)
	}
}

// SyncOverrides carries per-run overrides for a sync. A nil map, a nil
// StrictTDD or an empty SDDMode means "no override"; a non-nil empty map
// means "reset to defaults".
type SyncOverrides struct {
	TargetAgents           []AgentID
	ClaudeModelAssignments map[string]ClaudeModelAlias
	ClaudePhaseAssignments map[string]ClaudePhaseAssignment
	SDDMode                SDDModeID
	StrictTDD              *bool
}

// PlanStatus is the lifecycle state of a plan or of one of its steps.
type PlanStatus string

const (
	PlanStatusPending   PlanStatus = "pending"
	PlanStatusRunning   PlanStatus = "running"
	PlanStatusSucceeded PlanStatus = "succeeded"
	PlanStatusFailed    PlanStatus = "failed"
)

// RunResult is the outcome of a finished step.
type RunResult string

const (
	RunResultSkipped RunResult = "skipped"
	RunResultSuccess RunResult = "success"
	RunResultFailed  RunResult = "failed"
)

// PlanStep is one step of a Plan.
type PlanStep struct {
	ID     string
	Name   string
	Status PlanStatus
	Result RunResult
	Error  string
}

// Plan is an ordered set of steps for one Selection.
type Plan struct {
	ID        string
	Selection Selection
	Status    PlanStatus
	Steps     []PlanStep
}

// DefaultComponents returns the components installed by default, in order.
func DefaultComponents() []ComponentID {
	return []ComponentID{ComponentEngram, ComponentSkills, ComponentPermission, ComponentPersona}
}

// SupportsReceiptDrivenDevelopment reports whether agent has the review
// transport. The set must match the agents whose capability manifest
// advertises it.
func SupportsReceiptDrivenDevelopment(agent AgentID) bool {
	return agent == AgentClaudeCode
}
