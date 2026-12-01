package model

type Selection struct {
	Agents                      []AgentID
	Components                  []ComponentID
	Skills                      []SkillID
	Persona                     PersonaID
	Preset                      PresetID
	SDDMode                     SDDModeID
	StrictTDD                   bool
	ModelAssignments            map[string]ModelAssignment       // key = sub-agent name (e.g., "sdd-init")
	ClaudeModelAssignments      map[string]ClaudeModelAlias      // key = phase name; value = fable|opus|sonnet|haiku
	ClaudePhaseAssignments      map[string]ClaudePhaseAssignment // key = phase name; value = Claude model+effort
	KiroModelAssignments        map[string]KiroModelAlias        // key = phase name; value = Kiro-native model alias
	AntigravityModelAssignments map[string]AntigravityModelTier  // key = native agent role; value = agy model tier
	CommunityTools              []CommunityToolID                // optional cross-agent community tools/plugins
}

func (s Selection) HasCommunityTool(tool CommunityToolID) bool {
	for _, current := range s.CommunityTools {
		if current == tool {
			return true
		}
	}
	return false
}

func (s Selection) HasAgent(agent AgentID) bool {
	for _, current := range s.Agents {
		if current == agent {
			return true
		}
	}

	return false
}

func (s Selection) HasComponent(component ComponentID) bool {
	for _, current := range s.Components {
		if current == component {
			return true
		}
	}

	return false
}

// EnsureComponent appends component to s.Components when it is not already
// present. Used to re-enable a component that a persisted selection would
// otherwise drop, once the caller has explicitly requested work that only
// that component's sync stage can perform.
func (s *Selection) EnsureComponent(component ComponentID) {
	if s.HasComponent(component) {
		return
	}
	s.Components = append(s.Components, component)
}

// CarriesSDDWork reports whether the caller explicitly asked for OpenCode
// per-agent model assignment work: a model assignment override (including a
// non-nil empty map, which means "reset to defaults" and still requires a
// write).
//
// This is the shared rule used by both the CLI (RestorePersistedSelection)
// and the TUI (applyOverrides) sync entry points: a persisted component
// selection that omits "sdd" must not silently swallow that explicit
// request. See https://github.com/Gentleman-Programming/gentle-ai/issues/3430 —
// both entry points restore Components from state.json, dropping ComponentSDD
// whenever the persisted selection predates that component being chosen; the
// componentSyncStep that writes model assignments into
// ~/.config/opencode/opencode.json then never runs, yet the sync still
// reports success.
func CarriesSDDWork(modelAssignments map[string]ModelAssignment) bool {
	return modelAssignments != nil
}

// SyncOverrides holds optional overrides applied to the sync selection.
// Used when the TUI "Configure Models" flow needs to persist model assignments
// without re-running the full install pipeline.
//
// Nil fields mean "no override" — the sync uses defaults from BuildSyncSelection.
// A non-nil but empty map means "reset to defaults" (explicit clear).
type SyncOverrides struct {
	// TargetAgents forces TUI sync to run the adapter(s) affected by the
	// override, even when persisted install state omits them. This is used by
	// model/profile configurators, where the user picked a concrete target agent.
	TargetAgents                []AgentID
	ModelAssignments            map[string]ModelAssignment       // nil = no override; empty map = reset to defaults
	ClaudeModelAssignments      map[string]ClaudeModelAlias      // nil = no override; empty map = reset to defaults
	ClaudePhaseAssignments      map[string]ClaudePhaseAssignment // nil = no override; empty map = reset to defaults
	KiroModelAssignments        map[string]KiroModelAlias        // nil = no override; empty map = reset to defaults
	AntigravityModelAssignments map[string]AntigravityModelTier  // nil = no override; empty map = reset to defaults
	SDDMode                     SDDModeID                        // "" = no override; when non-empty, overrides the sync's default SDD mode
	StrictTDD                   *bool                            // nil = no override; non-nil = override strict TDD mode
}
