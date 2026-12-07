package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// persistInstallState merges newState into the stored install state under
// the state lock and writes it with the writer identity.
func persistInstallState(homeDir string, newState state.InstallState, agentIDs []string, flags InstallFlags, writer string) error {
	return withInstallStateLock(homeDir, func() error {
		var merged state.InstallState
		if len(flags.Agents) > 0 {
			explicit, err := mergeExplicitAgentInstallState(homeDir, newState, agentIDs, flags)
			if err != nil {
				return fmt.Errorf("merge explicit agent install state: %w", err)
			}
			merged = explicit
		} else {
			existing, err := state.Read(homeDir)
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					return err
				}
				existing = state.InstallState{}
			}
			merged = mergeFullInstallState(existing, newState)
		}
		merged.ManagedAssetDigest = writer
		merged.DropRetiredComponents()
		return state.WriteReconciled(homeDir, merged)
	})
}

// mergeExplicitAgentInstallState adds the explicitly installed agents to the
// stored state and replaces only what the command line set explicitly.
func mergeExplicitAgentInstallState(homeDir string, newState state.InstallState, agentIDs []string, flags InstallFlags) (state.InstallState, error) {
	existing, err := state.Read(homeDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return newState, nil
		}
		return state.InstallState{}, fmt.Errorf("read existing install state to merge agents [%s]: %w", strings.Join(agentIDs, ", "), err)
	}

	merged := state.MergeAgents(existing, agentIDs)
	if newState.ClaudeModelAssignments != nil {
		merged.ClaudeModelAssignments = newState.ClaudeModelAssignments
	}
	if newState.ClaudePhaseAssignments != nil {
		merged.ClaudePhaseAssignments = newState.ClaudePhaseAssignments
		merged.ClaudeModelAssignments = nil
	}
	if !merged.SelectionConfigured {
		merged.SelectionConfigured = newState.SelectionConfigured
		merged.Components = newState.Components
		merged.Skills = newState.Skills
		merged.Preset = newState.Preset
		merged.SDDMode = newState.SDDMode
	} else {
		if len(flags.Components) > 0 {
			merged.Components = newState.Components
		}
		if len(flags.Skills) > 0 {
			merged.Skills = newState.Skills
		}
		if flags.SDDMode != "" {
			merged.SDDMode = newState.SDDMode
		}
	}
	if newState.Persona != "" {
		merged.Persona = newState.Persona
		merged.PersonaPresent = true
	}
	return merged, nil
}

// mergeFullInstallState takes everything an install decides from the new
// state and keeps the rest of the existing one, including the recorded
// binary version.
func mergeFullInstallState(existing, newState state.InstallState) state.InstallState {
	merged := existing
	merged.InstalledAgents = newState.InstalledAgents
	merged.SelectionConfigured = newState.SelectionConfigured
	merged.Components = newState.Components
	merged.Skills = newState.Skills
	merged.Preset = newState.Preset
	merged.SDDMode = newState.SDDMode
	merged.StrictTDD = false
	merged.CommunityTools = newState.CommunityTools
	merged.CommunityToolsConfigured = newState.CommunityToolsConfigured
	merged.ClaudeModelAssignments = newState.ClaudeModelAssignments
	merged.ClaudePhaseAssignments = newState.ClaudePhaseAssignments
	merged.Persona = newState.Persona
	merged.PersonaPresent = newState.PersonaPresent
	return merged
}

// claudeAliasesToStrings converts model assignments for the state; nil
// stays nil.
func claudeAliasesToStrings(assignments map[string]model.ClaudeModelAlias) map[string]string {
	if assignments == nil {
		return nil
	}
	values := make(map[string]string, len(assignments))
	for role, alias := range assignments {
		values[role] = string(alias)
	}
	return values
}

// claudeLegacyAssignmentsForState records the legacy model assignments only
// when the selection has no phase assignments; the orchestrator key is not
// stored.
func claudeLegacyAssignmentsForState(selection model.Selection) map[string]string {
	if len(selection.ClaudePhaseAssignments) > 0 {
		return nil
	}
	values := claudeAliasesToStrings(selection.ClaudeModelAssignments)
	delete(values, "orchestrator")
	if len(values) == 0 {
		return nil
	}
	return values
}

// claudePhaseAssignmentsToState converts the valid phase assignments for the
// state, without the orchestrator; nil when none remain.
func claudePhaseAssignmentsToState(phases map[string]model.ClaudePhaseAssignment) map[string]state.ClaudePhaseAssignmentState {
	values := map[string]state.ClaudePhaseAssignmentState{}
	for phase, assignment := range phases {
		if phase == "orchestrator" || !assignment.Valid() {
			continue
		}
		values[phase] = state.ClaudePhaseAssignmentState{Model: string(assignment.Model), Effort: string(assignment.Effort)}
	}
	if len(values) == 0 {
		return nil
	}
	return values
}
