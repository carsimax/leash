package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
)

// confirmUninstallScreen applies Enter on the managed uninstall screens.
func (m Model) confirmUninstallScreen() (tea.Model, tea.Cmd) {
	switch m.Screen {
	case ScreenUninstallMode:
		m.confirmUninstallMode()
	case ScreenUninstall:
		m.confirmUninstallAgents()
	case ScreenUninstallComponents:
		m.confirmUninstallComponents()
	case ScreenUninstallEngramScope:
		m.confirmUninstallEngramScope()
	case ScreenUninstallConfirm:
		if m.OperationRunning {
			return m, nil
		}
		if m.Cursor != 0 {
			return m.leaveUninstallConfirm(), nil
		}
		m.OperationRunning = true
		m.OperationMode = "uninstall"
		return m, tea.Batch(tickCmd(), m.startUninstall())
	case ScreenUninstallResult:
		m = m.withResetUninstallState()
		m.setScreen(ScreenWelcome)
	}
	return m, nil
}

func (m *Model) confirmUninstallMode() {
	m.refreshUninstallEngramScope()
	options := screens.UninstallModeOptions()
	if m.Cursor == len(options) {
		m.setScreen(ScreenWelcome)
		return
	}
	if m.Cursor < 0 || m.Cursor > len(options) {
		return
	}
	m.UninstallMode = options[m.Cursor].Mode
	if m.UninstallMode == model.UninstallModePartial {
		m.setScreen(ScreenUninstall)
		return
	}
	m.UninstallAgents = allUninstallAgentIDs()
	m.UninstallComponents = defaultUninstallComponents()
	m.UninstallEngramScopeSelected = false
	m.setScreen(ScreenUninstallConfirm)
}

func (m *Model) confirmUninstallAgents() {
	count := len(screens.UninstallAgentOptions())
	switch {
	case m.Cursor < count:
		m.toggleCurrentUninstallAgent()
	case m.Cursor == count:
		if len(m.UninstallAgents) > 0 {
			m.setScreen(ScreenUninstallComponents)
		}
	case m.Cursor == count+1:
		m.setScreen(ScreenUninstallMode)
	}
}

func (m *Model) confirmUninstallComponents() {
	count := len(screens.UninstallComponentOptions())
	switch {
	case m.Cursor < count:
		m.toggleCurrentUninstallComponent()
	case m.Cursor == count:
		if len(m.UninstallComponents) == 0 {
			return
		}
		m.refreshUninstallEngramScope()
		if m.shouldShowUninstallEngramScopeSelection() {
			m.setScreen(ScreenUninstallEngramScope)
		} else {
			m.setScreen(ScreenUninstallConfirm)
		}
	case m.Cursor == count+1:
		m.setScreen(ScreenUninstall)
	}
}

func (m *Model) confirmUninstallEngramScope() {
	choices := 0
	if m.shouldShowUninstallEngramScopeSelection() {
		choices = 2
	}
	switch {
	case m.Cursor < choices:
		m.toggleCurrentUninstallEngramScope()
	case m.Cursor == choices:
		m.UninstallEngramScopeSelected = true
		m.setScreen(ScreenUninstallConfirm)
	case m.Cursor == choices+1:
		m.setScreen(m.uninstallScopeBackScreen())
	}
}

func (m Model) uninstallScopeBackScreen() Screen {
	if m.UninstallMode == model.UninstallModePartial {
		return ScreenUninstallComponents
	}
	return ScreenUninstallMode
}

func (m Model) leaveUninstallConfirm() Model {
	switch {
	case m.UninstallEngramScopeSelected:
		m.setScreen(ScreenUninstallEngramScope)
	case m.UninstallMode == model.UninstallModePartial:
		m.setScreen(ScreenUninstallComponents)
	default:
		m.setScreen(ScreenUninstallMode)
	}
	return m
}

// toggleCurrentOption applies the space key.
func (m *Model) toggleCurrentOption() {
	switch m.Screen {
	case ScreenUninstall:
		m.toggleCurrentUninstallAgent()
	case ScreenUninstallComponents:
		m.toggleCurrentUninstallComponent()
	case ScreenUninstallEngramScope:
		m.toggleCurrentUninstallEngramScope()
	}
}

func (m *Model) toggleCurrentUninstallAgent() {
	options := screens.UninstallAgentOptions()
	if m.Cursor < 0 || m.Cursor >= len(options) {
		return
	}
	m.UninstallAgents = toggleID(m.UninstallAgents, options[m.Cursor].ID)
}

func (m *Model) toggleCurrentUninstallComponent() {
	options := screens.UninstallComponentOptions()
	if m.Cursor < 0 || m.Cursor >= len(options) {
		return
	}
	m.UninstallComponents = toggleID(m.UninstallComponents, options[m.Cursor].ID)
}

func (m *Model) toggleCurrentUninstallEngramScope() {
	if !m.shouldShowUninstallEngramScopeSelection() {
		return
	}
	switch m.Cursor {
	case 0:
		m.UninstallEngramScope = model.EngramUninstallScopeProject
	case 1:
		m.UninstallEngramScope = model.EngramUninstallScopeGlobal
	}
}

// toggleID removes the first occurrence of id, or appends it when absent.
func toggleID[T comparable](ids []T, id T) []T {
	if index := slices.Index(ids, id); index >= 0 {
		return slices.Delete(slices.Clone(ids), index, index+1)
	}
	return append(slices.Clone(ids), id)
}

func allUninstallAgentIDs() []model.AgentID {
	options := screens.UninstallAgentOptions()
	ids := make([]model.AgentID, len(options))
	for i, option := range options {
		ids[i] = option.ID
	}
	return ids
}

func (m Model) hasSelectedComponent(id model.ComponentID) bool {
	return slices.Contains(m.UninstallComponents, id)
}

func (m Model) shouldShowUninstallEngramScopeSelection() bool {
	return m.hasSelectedComponent(model.ComponentEngram) && m.UninstallEngramProjectScopeAvailable
}

// refreshUninstallEngramScope recomputes whether a project-only Engram
// cleanup is possible and resets the scope choice.
func (m *Model) refreshUninstallEngramScope() {
	m.UninstallEngramProjectScopeAvailable = m.hasSelectedComponent(model.ComponentEngram) && detectProjectEngramData()
	m.UninstallEngramScope = model.EngramUninstallScopeGlobal
	m.UninstallEngramScopeSelected = false
}

// detectProjectEngramData reports whether the working directory holds a
// .engram directory.
func detectProjectEngramData() bool {
	cwd, err := osGetwdFn()
	if err != nil || strings.TrimSpace(cwd) == "" {
		return false
	}
	info, err := osStatPathFn(filepath.Join(cwd, ".engram"))
	return err == nil && info.IsDir()
}

// startUninstall builds the uninstall command from the current selection.
func (m Model) startUninstall() tea.Cmd {
	agentIDs := slices.Clone(m.UninstallAgents)
	componentIDs := slices.Clone(m.UninstallComponents)
	scope, scoped, mode := m.UninstallEngramScope, m.UninstallEngramScopeSelected, m.UninstallMode
	uninstallFn, scopedFn, syncFn := m.UninstallFn, m.UninstallWithEngramScopeFn, m.SyncFn
	return func() tea.Msg {
		if uninstallFn == nil && scopedFn == nil {
			return UninstallDoneMsg{Err: errors.New("uninstall function not configured")}
		}
		var msg UninstallDoneMsg
		if scopedFn != nil && scoped {
			msg.Result, msg.Err = scopedFn(agentIDs, componentIDs, scope)
		} else {
			// Pinned: a nil uninstallFn panics here.
			msg.Result, msg.Err = uninstallFn(agentIDs, componentIDs)
		}
		if msg.Err != nil {
			return msg
		}
		switch mode {
		case model.UninstallModeFullRemove:
			msg.Err = removeOwnBinary()
		case model.UninstallModeCleanInstall:
			if syncFn == nil {
				msg.SyncErr = errors.New("sync function not configured")
			} else {
				msg.SyncFiles, msg.SyncErr = syncFn(nil)
			}
		}
		return msg
	}
}

func removeOwnBinary() error {
	path, err := osExecutableFn()
	if err != nil {
		return fmt.Errorf("uninstall succeeded but failed to locate binary: %w", err)
	}
	if err := osRemoveFn(path); err != nil {
		return fmt.Errorf("uninstall succeeded but failed to remove binary at %q: %w", path, err)
	}
	return nil
}
