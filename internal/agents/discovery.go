package agents

import (
	"context"
	"os"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// InstalledAgent is a registered agent found on this machine with its
// existing config directory.
type InstalledAgent struct {
	ID        model.AgentID
	ConfigDir string
}

// DiscoverInstalled returns the registered agents that are detected and
// whose config directory exists, in identifier order. It returns nil when
// none qualifies, and it never creates anything.
func DiscoverInstalled(reg *Registry, homeDir string) []InstalledAgent {
	var found []InstalledAgent
	for _, id := range reg.SupportedAgents() {
		adapter, ok := reg.Get(id)
		if !ok {
			continue
		}
		installed, _, _, configFound, err := adapter.Detect(context.Background(), homeDir)
		if err != nil || (!installed && !configFound) {
			continue
		}
		dir := adapter.GlobalConfigDir(homeDir)
		if dir == "" {
			continue
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		found = append(found, InstalledAgent{ID: id, ConfigDir: dir})
	}
	return found
}

// ConfigRootsForBackup returns the config directory of every discovered
// agent, each listed once. The result is never nil.
func ConfigRootsForBackup(reg *Registry, homeDir string) []string {
	roots := []string{}
	for _, agent := range DiscoverInstalled(reg, homeDir) {
		if !slices.Contains(roots, agent.ConfigDir) {
			roots = append(roots, agent.ConfigDir)
		}
	}
	return roots
}

// SelectionScopeMode says where the set of agents to manage comes from.
type SelectionScopeMode uint8

const (
	// SelectionScopeFilesystemFallback: no selection was stored, so the
	// agents found on disk are used.
	SelectionScopeFilesystemFallback SelectionScopeMode = iota
	// SelectionScopeConfigured: the stored selection is authoritative, even
	// when it names no supported agent.
	SelectionScopeConfigured
	// SelectionScopeUnavailable: the install state could not be read, so
	// nothing may be assumed selected.
	SelectionScopeUnavailable
)

// SelectionScope is the user's agent selection as stored at install time.
type SelectionScope struct {
	Mode     SelectionScopeMode
	AgentIDs []model.AgentID
}

// SelectionScopeFromInstallState derives the selection from an install
// state. Stored names without an adapter are dropped; order and duplicates
// are kept. Any stored name, supported or not, makes the selection
// configured.
func SelectionScopeFromInstallState(s state.InstallState) SelectionScope {
	if len(s.InstalledAgents) == 0 && !s.SelectionConfigured {
		return SelectionScope{Mode: SelectionScopeFilesystemFallback}
	}
	var selected []model.AgentID
	for _, name := range s.InstalledAgents {
		if id := model.AgentID(name); hasAdapter(id) {
			selected = append(selected, id)
		}
	}
	return SelectionScope{Mode: SelectionScopeConfigured, AgentIDs: selected}
}

// ReadSelectionScope reads the selection from the install state under
// homeDir. A missing state file means filesystem fallback; a state that
// cannot be read means the selection is unavailable.
func ReadSelectionScope(homeDir string) SelectionScope {
	installState, err := state.Read(homeDir)
	switch {
	case err == nil:
		return SelectionScopeFromInstallState(installState)
	case os.IsNotExist(err):
		return SelectionScope{Mode: SelectionScopeFilesystemFallback}
	default:
		return SelectionScope{Mode: SelectionScopeUnavailable}
	}
}

// DiscoverSelected returns the discovered agents the user selected. It fails
// closed: with an unreadable install state it returns nil without probing
// anything, and a configured selection never widens to unselected agents.
func DiscoverSelected(reg *Registry, homeDir string) []InstalledAgent {
	scope := ReadSelectionScope(homeDir)
	switch scope.Mode {
	case SelectionScopeFilesystemFallback:
		return DiscoverInstalled(reg, homeDir)
	case SelectionScopeConfigured:
		var selected []InstalledAgent
		for _, agent := range DiscoverInstalled(reg, homeDir) {
			if slices.Contains(scope.AgentIDs, agent.ID) {
				selected = append(selected, agent)
			}
		}
		return selected
	default:
		return nil
	}
}
