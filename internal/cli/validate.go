package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// InstallInput is the validated form of the install flags.
type InstallInput struct {
	Selection                 model.Selection
	Scope                     InstallScope
	Channel                   InstallChannel
	DryRun                    bool
	ClaudeOrchestratorModules bool
}

// NormalizeInstallFlags validates parsed install flags and turns them into a
// selection. Agents default to the detected ones.
func NormalizeInstallFlags(flags InstallFlags, detection system.DetectionResult) (InstallInput, error) {
	agentIDs := defaultAgentsFromDetection(detection)
	if len(flags.Agents) > 0 {
		parsed, err := asAgentIDs(flags.Agents)
		if err != nil {
			return InstallInput{}, err
		}
		agentIDs = parsed
	}
	selection := model.Selection{
		Agents:         unique(agentIDs),
		Persona:        model.PersonaNeutral,
		Preset:         model.PresetFullGentleman,
		CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph},
	}

	components, err := normalizeComponents(flags.Components)
	if err != nil {
		return InstallInput{}, err
	}
	selection.Components = components

	skills, err := normalizeSkills(flags.Skills)
	if err != nil {
		return InstallInput{}, err
	}
	selection.Skills = skills

	mode, err := normalizeSDDMode(flags.SDDMode)
	if err != nil {
		return InstallInput{}, err
	}
	selection.SDDMode = mode

	scope, err := ResolveInstallScope(flags.Scope)
	if err != nil {
		return InstallInput{}, err
	}
	if flags.ClaudeOrchestratorModules {
		if err := validateClaudeOrchestratorModules(scope, selection.Agents); err != nil {
			return InstallInput{}, err
		}
	}

	channel, err := ResolveInstallChannel(flags.Channel)
	if err != nil {
		return InstallInput{}, err
	}

	return InstallInput{
		Selection:                 selection,
		Scope:                     scope,
		Channel:                   channel,
		DryRun:                    flags.DryRun,
		ClaudeOrchestratorModules: flags.ClaudeOrchestratorModules,
	}, nil
}

// validateClaudeOrchestratorModules checks that the module pilot opt-in has
// the global scope and Claude Code in the selection.
func validateClaudeOrchestratorModules(scope InstallScope, agentIDs []model.AgentID) error {
	rerunAgents := agentIDs
	if !slices.Contains(rerunAgents, model.AgentClaudeCode) {
		rerunAgents = append(slices.Clone(rerunAgents), model.AgentClaudeCode)
	}
	names := make([]string, 0, len(rerunAgents))
	for _, id := range rerunAgents {
		names = append(names, string(id))
	}
	agentList := strings.Join(names, ",")
	if scope != ScopeGlobal {
		return fmt.Errorf("--claude-orchestrator-modules requires --scope global, got %q; rerun lsh install --agent %s --scope global --claude-orchestrator-modules", scope, agentList)
	}
	if !slices.Contains(agentIDs, model.AgentClaudeCode) {
		return fmt.Errorf("--claude-orchestrator-modules requires the claude-code agent in the selection; rerun lsh install --agent %s --scope global --claude-orchestrator-modules", agentList)
	}
	return nil
}

// validateInstallModifierConsumers rejects --skill/--skills when the resolved
// install plan has no skills component to consume them.
func validateInstallModifierConsumers(flags InstallFlags, _ model.Selection, components []model.ComponentID) error {
	if len(flags.Skills) > 0 && !slices.Contains(components, model.ComponentSkills) {
		return errors.New("--skill/--skills requires component skills in the resolved install plan; rerun lsh install with --component skills added to your existing component list, or remove --skill/--skills")
	}
	return nil
}

// defaultAgentsFromDetection returns the supported agents whose config
// directory exists, or every catalog agent when none does.
func defaultAgentsFromDetection(detection system.DetectionResult) []model.AgentID {
	var found []model.AgentID
	for _, config := range detection.Configs {
		if config.Exists && catalog.IsSupportedAgent(model.AgentID(config.Agent)) {
			found = append(found, model.AgentID(config.Agent))
		}
	}
	if len(found) > 0 {
		return found
	}
	var all []model.AgentID
	for _, agent := range catalog.AllAgents() {
		all = append(all, agent.ID)
	}
	return all
}

// asAgentIDs converts flag values to agent IDs, accepting only catalog
// agents.
func asAgentIDs(values []string) ([]model.AgentID, error) {
	valid := make([]string, 0)
	for _, agent := range catalog.AllAgents() {
		valid = append(valid, string(agent.ID))
	}
	slices.Sort(valid)
	ids := make([]model.AgentID, 0, len(values))
	for _, value := range values {
		if !slices.Contains(valid, value) {
			return nil, fmt.Errorf("unsupported agent %q (valid: %s)", value, strings.Join(valid, ", "))
		}
		ids = append(ids, model.AgentID(value))
	}
	return ids, nil
}

// normalizePersona maps the accepted persona spellings to the one persona.
// The error quotes the value as given.
func normalizePersona(value string) (model.PersonaID, error) {
	switch strings.TrimSpace(value) {
	case "", string(model.PersonaNeutral), "gentleman", "custom":
		return model.PersonaNeutral, nil
	default:
		return "", fmt.Errorf("unsupported persona %q", value)
	}
}

// normalizeComponents validates component values against the catalog; none
// means the default components.
func normalizeComponents(values []string) ([]model.ComponentID, error) {
	if len(values) == 0 {
		return model.DefaultComponents(), nil
	}
	known := map[model.ComponentID]bool{}
	for _, component := range catalog.MVPComponents() {
		known[component.ID] = true
	}
	ids := make([]model.ComponentID, 0, len(values))
	for _, value := range values {
		id := model.ComponentID(value)
		if !known[id] {
			return nil, fmt.Errorf("unsupported component %q", value)
		}
		ids = append(ids, id)
	}
	return unique(ids), nil
}

// normalizeSkills validates skill values against the catalog; none means nil.
func normalizeSkills(values []string) ([]model.SkillID, error) {
	if len(values) == 0 {
		return nil, nil
	}
	known := map[model.SkillID]bool{}
	for _, skill := range catalog.MVPSkills() {
		known[skill.ID] = true
	}
	ids := make([]model.SkillID, 0, len(values))
	for _, value := range values {
		id := model.SkillID(value)
		if !known[id] {
			return nil, fmt.Errorf("unsupported skill %q", value)
		}
		ids = append(ids, id)
	}
	return unique(ids), nil
}

// normalizeSDDMode accepts a blank value, "single" or "multi".
func normalizeSDDMode(value string) (model.SDDModeID, error) {
	switch mode := model.SDDModeID(strings.TrimSpace(value)); mode {
	case "":
		return "", nil
	case model.SDDModeSingle, model.SDDModeMulti:
		return mode, nil
	default:
		return "", fmt.Errorf("unsupported sdd-mode %q (valid: single, multi)", value)
	}
}

// unique returns items without repeats, in first-seen order; never nil.
func unique[T comparable](items []T) []T {
	seen := make(map[T]bool, len(items))
	out := make([]T, 0, len(items))
	for _, item := range items {
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
