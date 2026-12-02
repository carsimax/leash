package tui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

type flowAction struct {
	key       tea.KeyMsg
	cursor    int
	setCursor bool
	runCmd    bool
}

var (
	enterKey = tea.KeyMsg{Type: tea.KeyEnter}
	escKey   = tea.KeyMsg{Type: tea.KeyEsc}
)

// TestFixedInstallFlowSkipsAgentPersonaPreset pins the one installer setup:
// Detection leads straight to the install plan with Claude Code, the neutral
// persona, the full preset and codegraph already selected.
func TestFixedInstallFlowSkipsAgentPersonaPreset(t *testing.T) {
	m := NewModel(system.DetectionResult{}, "dev")
	m = applyFlowAction(t, m, flowAction{key: enterKey, cursor: 0, setCursor: true})
	if m.Screen != ScreenDetection {
		t.Fatalf("Start installation = %v, want Detection", m.Screen)
	}
	m = applyFlowAction(t, m, flowAction{key: enterKey, cursor: 0, setCursor: true})
	if m.Screen != ScreenDependencyTree {
		t.Fatalf("Detection continue = %v, want DependencyTree", m.Screen)
	}
	assertViewSections(t, m.View(), "Install Plan", "Components to install", "Continue", "Back")

	got := m.Selection
	if !reflect.DeepEqual(got.Agents, []model.AgentID{model.AgentClaudeCode}) ||
		got.Persona != model.PersonaNeutral || got.Preset != model.PresetFullGentleman ||
		!reflect.DeepEqual(got.CommunityTools, []model.CommunityToolID{model.CommunityToolCodeGraph}) ||
		!reflect.DeepEqual(got.Components, model.DefaultComponents()) {
		t.Fatalf("selection = %+v, want claude-code/neutral/full-gentleman/[codegraph] with the full component set", got)
	}

	// The plan goes straight to the final review (no review choice), then back again.
	m = applyFlowAction(t, m, flowAction{key: enterKey, cursor: 0, setCursor: true})
	if m.Screen != ScreenReview {
		t.Fatalf("plan continue = %v, want Review", m.Screen)
	}
	assertViewSections(t, m.View(), "Review and Confirm", "claude-code", "neutral", "full-gentleman", "review ON")
	for name, action := range map[string]flowAction{
		"esc":           {key: escKey},
		"enter-on-back": {key: enterKey, cursor: 1, setCursor: true},
	} {
		if back := applyFlowAction(t, m, action); back.Screen != ScreenDependencyTree {
			t.Fatalf("Review %s = %v, want DependencyTree", name, back.Screen)
		}
	}
	m = applyFlowAction(t, m, flowAction{key: escKey})
	for name, action := range map[string]flowAction{
		"esc":           {key: escKey},
		"enter-on-back": {key: enterKey, cursor: 1, setCursor: true},
	} {
		if back := applyFlowAction(t, m, action); back.Screen != ScreenDetection {
			t.Fatalf("DependencyTree %s = %v, want Detection", name, back.Screen)
		}
	}
}

func applyFlowAction(t *testing.T, state Model, action flowAction) Model {
	t.Helper()
	if action.setCursor {
		state.Cursor = action.cursor
	}
	updated, cmd := state.Update(action.key)
	state = updated.(Model)
	if action.runCmd && cmd != nil {
		updated, _ = state.Update(cmd())
		state = updated.(Model)
	}
	return state
}

func assertViewSections(t *testing.T, view string, sections ...string) {
	t.Helper()
	for _, section := range sections {
		if !strings.Contains(view, section) {
			t.Fatalf("rendering missing %q:\n%s", section, view)
		}
	}
}
