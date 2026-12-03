package screens

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestClaudeShortTerminalShowsFocusedRDDRowsAndConfirm(t *testing.T) {
	picker := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	picker.Mode = ClaudeModePhaseList
	for _, role := range []string{"risk", "readability", "reliability", "resilience", "refuter", "validator"} {
		for row, phase := range claudePhases {
			if phase != role {
				continue
			}
			view := RenderClaudeModelPicker(picker, row, 12)
			if !strings.Contains(view, claudePhaseLabels[role]) || len(strings.Split(view, "\n")) > 12 {
				t.Errorf("role %s not visible within 12 lines: %q", role, view)
			}
		}
	}
	view := RenderClaudeModelPicker(picker, len(claudePhases), 12)
	if !strings.Contains(view, "Confirm") || len(strings.Split(view, "\n")) > 12 {
		t.Errorf("Confirm not visible within 12 lines: %q", view)
	}
}

func TestClaudePickerPreservesLegacyAssignmentsWithoutShowingRows(t *testing.T) {
	legacy := model.ClaudePhaseAssignment{Model: model.ClaudeModelFable, Effort: model.ClaudeEffortHigh}
	picker := NewClaudeModelPickerStateFromPhaseAssignments(map[string]model.ClaudePhaseAssignment{"sdd-propose": legacy})
	if strings.Contains(RenderClaudeModelPicker(picker, 0), "Propose") {
		t.Fatal("legacy SDD role is visible")
	}
	_, saved := HandleClaudeModelPickerNav("enter", &picker, ClaudeModelPickerOptionCount(picker)-2)
	if saved["sdd-propose"] != legacy {
		t.Fatalf("legacy assignment changed: %+v", saved["sdd-propose"])
	}
}

func TestClaudePickerOffersOnlyActiveRoles(t *testing.T) {
	picker := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	rows := RenderClaudeModelPicker(picker, 0)
	for _, role := range []string{"ODD Explorer", "ODD Worker", "ODD Verify", "review Risk", "review Validator"} {
		if !strings.Contains(rows, role) {
			t.Errorf("missing active role %q: %s", role, rows)
		}
	}
	// General delegation only fills roles outside the default table, so it is not editable.
	for _, role := range []string{"sdd-", "SDD phase", "Explore   ", "Apply   ", "General delegation"} {
		if strings.Contains(rows, role) {
			t.Errorf("retired SDD role %q visible: %s", role, rows)
		}
	}
}

func TestClaudePickerSavesAndReopensNativeReviewRoles(t *testing.T) {
	roles := []string{"risk", "readability", "reliability", "resilience", "refuter", "validator"}
	picker := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	for _, role := range roles {
		row := -1
		for i, key := range claudePhases {
			if key == role {
				row = i
				break
			}
		}
		if row < 0 || claudePhaseLabels[role] == "" {
			t.Fatalf("missing custom picker row for %s", role)
		}
		HandleClaudeModelPickerNav("enter", &picker, row)
		if picker.SelectedPhase != role {
			t.Fatalf("selected %q, want %q", picker.SelectedPhase, role)
		}
		HandleClaudeModelPickerNav("enter", &picker, 3) // haiku
		HandleClaudeModelPickerNav("enter", &picker, 0) // default effort
	}
	_, saved := HandleClaudeModelPickerNav("enter", &picker, len(claudePhases))
	if saved == nil {
		t.Fatal("confirm did not return assignments")
	}
	reopened := NewClaudeModelPickerStateFromPhaseAssignments(saved)
	for _, role := range roles {
		if reopened.Assignments[role].Model != model.ClaudeModelHaiku {
			t.Errorf("reopened %s = %v, want haiku", role, reopened.Assignments[role])
		}
	}
}

func TestClaudePickerOpensOnRoleListAndConfirmPersistsEveryRole(t *testing.T) {
	picker := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	if picker.Mode != ClaudeModePhaseList {
		t.Fatalf("Mode = %v, want the role list", picker.Mode)
	}
	if out := RenderClaudeModelPicker(picker, 0); strings.Contains(out, "balanced") || strings.Contains(out, "Current:") {
		t.Fatalf("picker still renders presets:\n%s", out)
	}
	handled, saved := HandleClaudeModelPickerNav("enter", &picker, len(claudePhases))
	if !handled {
		t.Fatal("Confirm not handled")
	}
	defaults := model.ClaudeDefaultAssignments()
	for _, role := range claudePhases {
		if saved[role] != defaults[role] {
			t.Errorf("saved[%q] = %+v, want displayed default %+v", role, saved[role], defaults[role])
		}
	}
}

func TestNewClaudeModelPickerStateFromPhaseAssignmentsOverlaysValidSavedRoles(t *testing.T) {
	saved := map[string]model.ClaudePhaseAssignment{
		"risk":         {Model: model.ClaudeModelSonnet, Effort: model.ClaudeEffortHigh},
		"lsh-verify":   {Model: "bogus"},
		"orchestrator": {Model: model.ClaudeModelOpus},
	}
	state := NewClaudeModelPickerStateFromPhaseAssignments(saved)
	if got := state.Assignments["risk"]; got != saved["risk"] {
		t.Errorf("risk = %+v, want saved %+v", got, saved["risk"])
	}
	if got, want := state.Assignments["lsh-verify"], model.ClaudeDefaultAssignments()["lsh-verify"]; got != want {
		t.Errorf("invalid lsh-verify = %+v, want default %+v", got, want)
	}
	if got := state.Assignments["orchestrator"]; got != saved["orchestrator"] {
		t.Errorf("hidden orchestrator key = %+v, want preserved", got)
	}
	saved["risk"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}
	if state.Assignments["risk"].Model == model.ClaudeModelHaiku {
		t.Error("Assignments shares memory with the input map")
	}
}

func TestHandlePhaseNav_EnterPhaseOpensModelSelect(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)

	handled, assignments := HandleClaudeModelPickerNav("enter", &state, 0)
	if !handled {
		t.Fatal("enter on a phase row should be handled")
	}
	if assignments != nil {
		t.Fatal("editing a phase should not confirm the screen")
	}
	if state.Mode != ClaudeModeModelSelect {
		t.Fatalf("Mode = %v, want ClaudeModeModelSelect", state.Mode)
	}
	if state.SelectedPhase != claudePhases[0] {
		t.Fatalf("SelectedPhase = %q, want %q", state.SelectedPhase, claudePhases[0])
	}
}

func TestHandleModelSelect_SelectsModelThenEffort(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	state.Mode = ClaudeModeModelSelect
	state.SelectedPhase = claudePhases[0]

	handled, assignments := HandleClaudeModelPickerNav("enter", &state, 1) // opus
	if !handled || assignments != nil {
		t.Fatalf("enter on model row = handled %v assignments %v, want handled with nil assignments", handled, assignments)
	}
	if got := state.Assignments[claudePhases[0]].Model; got != model.ClaudeModelOpus {
		t.Fatalf("selected model = %q, want opus", got)
	}
	if state.Mode != ClaudeModeEffortSelect {
		t.Fatalf("Mode = %v, want ClaudeModeEffortSelect", state.Mode)
	}
}

func TestHandlePhaseNav_ConfirmAndBackRows(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)

	handled, assignments := HandleClaudeModelPickerNav("enter", &state, len(claudePhases))
	if !handled {
		t.Fatal("enter on Confirm row should be handled")
	}
	if assignments == nil {
		t.Fatal("enter on Confirm row should return assignments")
	}

	handled, assignments = HandleClaudeModelPickerNav("enter", &state, len(claudePhases)+1)
	if handled || assignments != nil {
		t.Fatalf("Back row = handled %v assignments %v, want unhandled so the caller leaves", handled, assignments)
	}
}

func TestSonnetXHighSelectionAndRendering(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	state.Mode = ClaudeModeEffortSelect
	phase := claudePhases[0]
	state.SelectedPhase = phase
	state.Assignments[phase] = model.ClaudePhaseAssignment{Model: model.ClaudeModelSonnet}

	out := RenderClaudeModelPicker(state, 0)
	if !strings.Contains(out, "xhigh") {
		t.Fatalf("Sonnet effort picker does not offer xhigh:\n%s", out)
	}
	handled, assignments := HandleClaudeModelPickerNav("enter", &state, 4) // xhigh
	if !handled || assignments != nil || state.Mode != ClaudeModePhaseList {
		t.Fatalf("effort selection = handled %v assignments %v mode %v", handled, assignments, state.Mode)
	}
	if got := state.Assignments[phase]; got.Model != model.ClaudeModelSonnet || got.Effort != model.ClaudeEffortXHigh {
		t.Fatalf("assignment = %+v, want sonnet/xhigh", got)
	}
	if out := RenderClaudeModelPicker(state, 0); !strings.Contains(out, "[xhigh]") {
		t.Fatalf("saved Sonnet xhigh effort not rendered:\n%s", out)
	}
}

func TestHandleEffortSelect_OnlyOffersSupportedEfforts(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	phase := claudePhases[0]
	state.SelectedPhase = phase

	state.Mode = ClaudeModeModelSelect
	_, _ = HandleClaudeModelPickerNav("enter", &state, 3) // haiku
	if state.Mode != ClaudeModeEffortSelect {
		t.Fatalf("haiku should offer effort select, mode = %v", state.Mode)
	}

	state.Mode = ClaudeModeEffortSelect
	state.Assignments[phase] = model.ClaudePhaseAssignment{Model: model.ClaudeModelOpus}
	_, _ = HandleClaudeModelPickerNav("enter", &state, 1) // low
	if got := state.Assignments[phase].Effort; got != model.ClaudeEffortLow {
		t.Fatalf("opus selected effort = %q, want low", got)
	}
	if state.Mode != ClaudeModePhaseList {
		t.Fatalf("effort selection should return to phase list, mode = %v", state.Mode)
	}
}

// TestRenderClaudeModelPicker_RendersFable verifies that the role list
// renders the [fable] badge for a fable-assigned phase and explains the
// explicit model/effort selection flow.
func TestRenderClaudeModelPicker_RendersFable(t *testing.T) {
	state := NewClaudeModelPickerStateFromAssignments(map[string]model.ClaudeModelAlias{
		"lsh-explore": model.ClaudeModelFable,
	})

	out := RenderClaudeModelPicker(state, 0)
	if !strings.Contains(out, "[fable]") {
		t.Errorf("expected [fable] tag in role list render, got:\n%s", out)
	}
	if !strings.Contains(out, "choose its model, then choose a supported effort") {
		t.Errorf("expected explicit model/effort help text, got:\n%s", out)
	}
}

// The review roles configure the claude -p reviewers, not installed agent
// files, so the picker keeps offering all six with a label.
func TestClaudePickerKeepsEverySixReviewRole(t *testing.T) {
	for _, role := range []string{"risk", "readability", "reliability", "resilience", "refuter", "validator"} {
		found := false
		for _, phase := range claudePhases {
			found = found || phase == role
		}
		if !found || claudePhaseLabels[role] == "" {
			t.Errorf("review role %q missing from the picker (listed=%v label=%q)", role, found, claudePhaseLabels[role])
		}
	}
}
