package screens

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// ClaudePickerMode is the list the model picker currently shows.
type ClaudePickerMode int

const (
	ClaudeModePhaseList ClaudePickerMode = iota
	ClaudeModeModelSelect
	ClaudeModeEffortSelect
)

// ClaudeModelPickerState is the model picker's state. Copies of a state share
// one Assignments map.
type ClaudeModelPickerState struct {
	Assignments   map[string]model.ClaudePhaseAssignment
	Mode          ClaudePickerMode
	SelectedPhase string
}

// claudePhases lists the role keys in display order.
var claudePhases = []string{
	"lsh-explore",
	"lsh-work",
	"lsh-verify",
	"lsh-judge-a",
	"lsh-judge-b",
	"lsh-fix",
	"risk",
	"readability",
	"reliability",
	"resilience",
	"refuter",
	"validator",
}

// claudePhaseLabels maps a role key to its display label.
var claudePhaseLabels = map[string]string{
	"lsh-explore": "ODD Explorer",
	"lsh-work":    "ODD Worker",
	"lsh-verify":  "ODD Verify",
	"lsh-judge-a": "JD Judge A",
	"lsh-judge-b": "JD Judge B",
	"lsh-fix":     "JD Fix Agent",
	"risk":        "review Risk",
	"readability": "review Readability",
	"reliability": "review Reliability",
	"resilience":  "review Resilience",
	"refuter":     "review Refuter",
	"validator":   "review Validator",
}

// claudePickerModels lists the models in the order the model list shows them.
var claudePickerModels = []model.ClaudeModelAlias{
	model.ClaudeModelFable,
	model.ClaudeModelOpus,
	model.ClaudeModelSonnet,
	model.ClaudeModelHaiku,
}

const (
	pickerConfirmLabel = "Confirm"
	pickerBackLabel    = "← Back"
	// pickerChromeRows is the number of rows around the role list: title,
	// subtitle, key hints and the blank rows between them.
	pickerChromeRows = 6
	// pickerFullHeight is the smallest height that shows every role row.
	pickerFullHeight = 20
)

// NewClaudeModelPickerStateFromAssignments builds a picker state from
// model-only assignments.
func NewClaudeModelPickerStateFromAssignments(assignments map[string]model.ClaudeModelAlias) ClaudeModelPickerState {
	return NewClaudeModelPickerStateFromPhaseAssignments(model.ClaudePhaseAssignmentsFromLegacy(assignments))
}

// NewClaudeModelPickerStateFromPhaseAssignments builds a picker state from the
// built-in defaults overlaid with the saved assignments. An invalid saved
// value never replaces a built-in role; saved entries under other keys are
// kept as they are.
func NewClaudeModelPickerStateFromPhaseAssignments(assignments map[string]model.ClaudePhaseAssignment) ClaudeModelPickerState {
	defaults := model.ClaudeDefaultAssignments()
	merged := make(map[string]model.ClaudePhaseAssignment, len(defaults)+len(assignments))
	for role, assignment := range defaults {
		merged[role] = assignment
	}
	for role, assignment := range assignments {
		if _, builtin := defaults[role]; builtin && !assignment.Valid() {
			continue
		}
		merged[role] = assignment
	}
	return ClaudeModelPickerState{Assignments: merged, Mode: ClaudeModePhaseList}
}

// ClaudeModelPickerOptionCount returns the number of cursor positions of the
// list the state shows.
func ClaudeModelPickerOptionCount(state ClaudeModelPickerState) int {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return len(claudePickerModels) + 1
	case ClaudeModeEffortSelect:
		return len(selectedEfforts(state)) + 1
	default:
		return len(claudePhases) + 2
	}
}

// HandleClaudeModelPickerNav applies a key to the picker. It reports whether
// the picker consumed the key; assignments is non-nil only when the user
// confirmed.
func HandleClaudeModelPickerNav(key string, state *ClaudeModelPickerState, cursor int) (handled bool, assignments map[string]model.ClaudePhaseAssignment) {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return modelListKey(key, state, cursor), nil
	case ClaudeModeEffortSelect:
		return effortListKey(key, state, cursor), nil
	default:
		return roleListKey(key, state, cursor)
	}
}

func roleListKey(key string, state *ClaudeModelPickerState, cursor int) (bool, map[string]model.ClaudePhaseAssignment) {
	if key != "enter" || cursor < 0 {
		return false, nil
	}
	switch {
	case cursor < len(claudePhases):
		state.SelectedPhase = claudePhases[cursor]
		state.Mode = ClaudeModeModelSelect
		return true, nil
	case cursor == len(claudePhases):
		confirmed := make(map[string]model.ClaudePhaseAssignment, len(state.Assignments))
		for role, assignment := range state.Assignments {
			confirmed[role] = assignment
		}
		return true, confirmed
	default:
		return false, nil
	}
}

func modelListKey(key string, state *ClaudeModelPickerState, cursor int) bool {
	switch key {
	case "esc":
		state.Mode = ClaudeModePhaseList
		return true
	case "enter":
		if cursor < 0 || cursor >= len(claudePickerModels) {
			state.Mode = ClaudeModePhaseList
			return true
		}
		assignment := state.Assignments[state.SelectedPhase]
		assignment.Model = claudePickerModels[cursor]
		if !model.ClaudeEffortAllowedForModel(assignment.Model, assignment.Effort) {
			assignment.Effort = model.ClaudeEffortDefault
		}
		storeAssignment(state, assignment)
		state.Mode = ClaudeModePhaseList
		if len(model.ClaudeEffortsForModel(assignment.Model)) > 1 {
			state.Mode = ClaudeModeEffortSelect
		}
		return true
	default:
		return false
	}
}

func effortListKey(key string, state *ClaudeModelPickerState, cursor int) bool {
	switch key {
	case "esc":
		state.Mode = ClaudeModeModelSelect
		return true
	case "enter":
		efforts := selectedEfforts(*state)
		if cursor < 0 || cursor >= len(efforts) {
			state.Mode = ClaudeModeModelSelect
			return true
		}
		assignment := state.Assignments[state.SelectedPhase]
		assignment.Effort = efforts[cursor]
		storeAssignment(state, assignment)
		state.Mode = ClaudeModePhaseList
		return true
	default:
		return false
	}
}

// storeAssignment writes the selected role's assignment into the shared map.
func storeAssignment(state *ClaudeModelPickerState, assignment model.ClaudePhaseAssignment) {
	if state.Assignments == nil {
		state.Assignments = map[string]model.ClaudePhaseAssignment{}
	}
	state.Assignments[state.SelectedPhase] = assignment
}

// selectedEfforts returns the efforts offered for the selected role's model.
func selectedEfforts(state ClaudeModelPickerState) []model.ClaudeEffort {
	return model.ClaudeEffortsForModel(state.Assignments[state.SelectedPhase].Model)
}

// RenderClaudeModelPicker renders the list the state shows. Only the first
// height is read, and only the role list uses it.
func RenderClaudeModelPicker(state ClaudeModelPickerState, cursor int, height ...int) string {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return renderModelList(state, cursor)
	case ClaudeModeEffortSelect:
		return renderEffortList(state, cursor)
	default:
		available := 0
		if len(height) > 0 {
			available = height[0]
		}
		return renderRoleList(state, cursor, available)
	}
}

func renderRoleList(state ClaudeModelPickerState, cursor, height int) string {
	defaults := model.ClaudeDefaultAssignments()
	list := make([]string, 0, len(claudePhases)+2)
	for i, role := range claudePhases {
		shown := shownAssignment(state.Assignments[role], defaults[role])
		text := fmt.Sprintf("%-20s %s %s", claudePhaseLabels[role], modelTag(shown.Model), effortTag(shown.Effort))
		list = append(list, optionRow(text, i == cursor))
	}
	list = append(list, optionRows([]string{pickerConfirmLabel, pickerBackLabel}, cursor-len(claudePhases))...)

	var view rows
	view.add(
		styles.TitleStyle.Render("Claude Model Assignments"),
		"",
		styles.SubtextStyle.Render("Select a role to choose its model, then choose a supported effort level."),
		"",
	)
	view.add(roleWindow(list, cursor, height)...)
	view.add("", styles.HelpStyle.Render("j/k: navigate • enter: edit role / confirm • esc: back"))
	return view.String()
}

// shownAssignment is what a role row displays: the stored assignment, or the
// built-in one when the stored model is not valid, with an effort the model
// does not offer shown as the default.
func shownAssignment(stored, builtin model.ClaudePhaseAssignment) model.ClaudePhaseAssignment {
	shown := stored
	if !shown.Model.Valid() {
		shown = builtin
	}
	if !model.ClaudeEffortAllowedForModel(shown.Model, shown.Effort) {
		shown.Effort = model.ClaudeEffortDefault
	}
	return shown
}

// roleWindow returns the rows that fit the height, scrolled so the cursor row
// is visible.
func roleWindow(list []string, cursor, height int) []string {
	if height <= 0 || height >= pickerFullHeight {
		return list
	}
	visible := min(max(1, height-pickerChromeRows), len(list))
	start := min(max(cursor-visible+1, 0), len(list)-visible)
	return list[start : start+visible]
}

func renderModelList(state ClaudeModelPickerState, cursor int) string {
	current := string(state.Assignments[state.SelectedPhase].Model)
	var view rows
	view.add(
		styles.TitleStyle.Render("Select Claude model"),
		styles.SubtextStyle.Render(claudePhaseLabels[state.SelectedPhase]+" — current "+current),
		"",
	)
	for i, alias := range claudePickerModels {
		names := make([]string, 0, 6)
		for _, effort := range model.ClaudeEffortsForModel(alias) {
			names = append(names, effortName(effort))
		}
		view.add(optionRow(fmt.Sprintf("%-8s %s", alias, strings.Join(names, ", ")), i == cursor))
	}
	view.add("")
	view.add(optionRows([]string{pickerBackLabel}, cursor-len(claudePickerModels))...)
	view.add("", styles.HelpStyle.Render("j/k: navigate • enter: select model • esc: back"))
	return view.String()
}

func renderEffortList(state ClaudeModelPickerState, cursor int) string {
	current := string(state.Assignments[state.SelectedPhase].Model)
	efforts := selectedEfforts(state)
	var view rows
	view.add(
		styles.TitleStyle.Render("Select Claude effort"),
		styles.SubtextStyle.Render(claudePhaseLabels[state.SelectedPhase]+" — model "+current),
		"",
	)
	for i, effort := range efforts {
		view.add(optionRow(effortName(effort), i == cursor))
	}
	view.add("")
	view.add(optionRows([]string{pickerBackLabel}, cursor-len(efforts))...)
	view.add("", styles.HelpStyle.Render("j/k: navigate • enter: select effort • esc: back to model"))
	return view.String()
}

// effortName is the display name of an effort; the default one is empty.
func effortName(effort model.ClaudeEffort) string {
	if effort == model.ClaudeEffortDefault {
		return "default"
	}
	return string(effort)
}

func effortTag(effort model.ClaudeEffort) string {
	if effort == model.ClaudeEffortDefault {
		return styles.SubtextStyle.Render("[default]")
	}
	return styles.WarningStyle.Render("[" + string(effort) + "]")
}

func modelTag(alias model.ClaudeModelAlias) string {
	switch alias {
	case model.ClaudeModelFable:
		return styles.TitleStyle.Render("[fable]")
	case model.ClaudeModelOpus:
		return styles.WarningStyle.Render("[opus]")
	case model.ClaudeModelHaiku:
		return styles.SubtextStyle.Render("[haiku]")
	default:
		return styles.SuccessStyle.Render("[sonnet]")
	}
}
