package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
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
	m := installReviewModeStatusFixture(NewModel(system.DetectionResult{}, "dev"))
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
		!reflect.DeepEqual(got.Components, model.ComponentsForPreset(model.PresetFullGentleman, model.PersonaNeutral)) {
		t.Fatalf("selection = %+v, want claude-code/neutral/full-gentleman/[codegraph] with the full component set", got)
	}

	// Forward through the RDD choice and the final review, then back again.
	m = applyFlowAction(t, m, flowAction{key: enterKey, runCmd: true})
	if m.Screen != ScreenInstallReviewMode {
		t.Fatalf("plan continue = %v, want InstallReviewMode", m.Screen)
	}
	m = applyFlowAction(t, m, flowAction{key: enterKey, cursor: 1, setCursor: true})
	if m.Screen != ScreenReview || !m.InstallReviewModeChoiceSet || m.InstallReviewModeEnabled {
		t.Fatalf("RDD OFF = screen %v set %v enabled %v, want Review and OFF", m.Screen, m.InstallReviewModeChoiceSet, m.InstallReviewModeEnabled)
	}
	assertViewSections(t, m.View(), "Review and Confirm", "claude-code", "neutral", "full-gentleman", "RDD OFF")
	m = applyFlowAction(t, m, flowAction{key: escKey})
	if m.Screen != ScreenInstallReviewMode || m.Cursor != 1 {
		t.Fatalf("review Esc = screen %v cursor %d, want RDD choice with OFF selected", m.Screen, m.Cursor)
	}
	m = applyFlowAction(t, m, flowAction{key: escKey})
	if m.Screen != ScreenDependencyTree {
		t.Fatalf("RDD choice Esc = %v, want DependencyTree", m.Screen)
	}
	for name, action := range map[string]flowAction{
		"esc":           {key: escKey},
		"enter-on-back": {key: enterKey, cursor: 1, setCursor: true},
	} {
		if back := applyFlowAction(t, m, action); back.Screen != ScreenDetection {
			t.Fatalf("DependencyTree %s = %v, want Detection", name, back.Screen)
		}
	}
}

// TestStartInstallationRestoresCodegraphAfterStandaloneTools guards the
// default against the standalone Community Tools menu, which clears the
// shared selection when it exits.
func TestStartInstallationRestoresCodegraphAfterStandaloneTools(t *testing.T) {
	m := NewModel(system.DetectionResult{}, "dev")
	m.Selection.CommunityTools = nil
	m = applyFlowAction(t, m, flowAction{key: enterKey, cursor: 0, setCursor: true})
	if !reflect.DeepEqual(m.Selection.CommunityTools, []model.CommunityToolID{model.CommunityToolCodeGraph}) {
		t.Fatalf("CommunityTools = %v, want [codegraph]", m.Selection.CommunityTools)
	}
}

func installReviewModeStatusFixture(state Model) Model {
	state.ReviewModeCwdFn = func() (string, error) { return "/isolated-repo", nil }
	state.ReviewModeStatusFn = func(context.Context, string) (reviewtransaction.RDDModeStatus, error) {
		return reviewtransaction.RDDModeStatus{Schema: reviewtransaction.RDDModeStatusSchema, Global: reviewtransaction.RDDModeUnset}, nil
	}
	return state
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
