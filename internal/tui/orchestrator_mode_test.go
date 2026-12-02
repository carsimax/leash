package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestOrchestratorModeTUILoadToggleAndSync(t *testing.T) {
	stored, sets, syncs := "full-delegation", []string{}, 0
	m := NewModel(system.DetectionResult{}, "dev")
	m.OrchestratorModeGetFn = func() (string, error) { return stored, nil }
	m.OrchestratorModeSetFn = func(mode string) (bool, error) { sets = append(sets, mode); stored = mode; return true, nil }
	m.SyncFn = func(*model.SyncOverrides) ([]string, error) { syncs++; return nil, nil }

	m.Cursor = welcomeCursor(t, m, "Orchestrator mode")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settleReviewMode(t, updated.(Model), cmd)
	view := m.View()
	if m.Screen != ScreenOrchestratorMode || !strings.Contains(view, "currently FULL DELEGATION") || !strings.Contains(view, "Switch to organic") {
		t.Fatalf("load view:\n%s", view)
	}

	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	msg := cmd().(tea.BatchMsg)[0]()
	updated, cmd = m.Update(msg)
	m = updated.(Model)
	if len(sets) != 1 || sets[0] != "organic" || m.Screen != ScreenSync || !m.OperationRunning {
		t.Fatalf("toggle: sets %v screen %v running %v", sets, m.Screen, m.OperationRunning)
	}
	done := cmd().(tea.BatchMsg)
	for _, c := range done {
		if c == nil {
			continue
		}
		if _, ok := c().(SyncDoneMsg); ok {
			break
		}
	}
	if syncs != 1 {
		t.Fatalf("sync runs = %d, want 1", syncs)
	}
}

func TestOrchestratorModeTUIBackAndEsc(t *testing.T) {
	m := NewModel(system.DetectionResult{}, "dev")
	m.OrchestratorModeGetFn = func() (string, error) { return "organic", nil }
	m.Cursor = welcomeCursor(t, m, "Orchestrator mode")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settleReviewMode(t, updated.(Model), cmd)
	if !strings.Contains(m.View(), "Switch to full delegation") {
		t.Fatalf("view:\n%s", m.View())
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := updated.(Model).Screen; got != ScreenWelcome {
		t.Fatalf("esc screen = %v", got)
	}
}

func TestOrchestratorModeTUIToggleFromOrganic(t *testing.T) {
	sets := []string{}
	m := NewModel(system.DetectionResult{}, "dev")
	m.OrchestratorModeGetFn = func() (string, error) { return "organic", nil }
	m.OrchestratorModeSetFn = func(mode string) (bool, error) { sets = append(sets, mode); return true, nil }
	m.SyncFn = func(*model.SyncOverrides) ([]string, error) { return nil, nil }
	m.Cursor = welcomeCursor(t, m, "Orchestrator mode")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settleReviewMode(t, updated.(Model), cmd)
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(cmd().(tea.BatchMsg)[0]())
	m = updated.(Model)
	if len(sets) != 1 || sets[0] != "full-delegation" || m.Screen != ScreenSync {
		t.Fatalf("toggle: sets %v screen %v", sets, m.Screen)
	}
}
