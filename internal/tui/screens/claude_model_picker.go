package screens

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// claudePhases is the ordered list of model-assignment keys shown by the picker.
var claudePhases = []string{
	"odd-explorer",
	"odd-worker",
	"odd-verify",
	"jd-judge-a",
	"jd-judge-b",
	"jd-fix-agent",
	"risk",
	"readability",
	"reliability",
	"resilience",
	"refuter",
	"validator",
	"default",
}

// claudePhaseLabels are the human-readable labels for each configurable
// agent role (ODD, JD, RDD, and the general delegation row).
var claudePhaseLabels = map[string]string{
	"odd-explorer": "ODD Explorer",
	"odd-worker":   "ODD Worker",
	"odd-verify":   "ODD Verify",
	"jd-judge-a":   "JD Judge A",
	"jd-judge-b":   "JD Judge B",
	"jd-fix-agent": "JD Fix Agent",
	"risk":         "RDD Risk",
	"readability":  "RDD Readability",
	"reliability":  "RDD Reliability",
	"resilience":   "RDD Resilience",
	"refuter":      "RDD Refuter",
	"validator":    "RDD Validator",
	"default":      "General delegation",
}

// claudeAliasOrder defines the display order in the model selection screen.
var claudeAliasOrder = []model.ClaudeModelAlias{
	model.ClaudeModelFable,
	model.ClaudeModelOpus,
	model.ClaudeModelSonnet,
	model.ClaudeModelHaiku,
}

// ClaudePickerMode identifies the current Claude picker sub-screen.
type ClaudePickerMode int

const (
	ClaudeModePhaseList ClaudePickerMode = iota
	ClaudeModeModelSelect
	ClaudeModeEffortSelect
)

// ClaudeModelPickerState holds navigation state for the Claude model picker screen.
type ClaudeModelPickerState struct {
	// CustomAssignments holds the model+effort assignment of every role. It
	// starts from model.ClaudeDefaultAssignments, so Confirm persists exactly
	// what the role list shows.
	CustomAssignments map[string]model.ClaudePhaseAssignment

	// Mode identifies which picker sub-screen is active.
	Mode ClaudePickerMode

	// SelectedPhase is the phase currently being edited in model/effort sub-screens.
	SelectedPhase string
}

// NewClaudeModelPickerStateFromAssignments returns the picker state initialized
// from previously persisted model-only Claude assignments.
func NewClaudeModelPickerStateFromAssignments(assignments map[string]model.ClaudeModelAlias) ClaudeModelPickerState {
	return NewClaudeModelPickerStateFromPhaseAssignments(model.ClaudePhaseAssignmentsFromLegacy(assignments))
}

// NewClaudeModelPickerStateFromPhaseAssignments returns the picker state with
// the built-in role defaults overlaid by the valid saved assignments. Keys the
// picker does not show (for example the orchestrator) are kept unchanged.
func NewClaudeModelPickerStateFromPhaseAssignments(assignments map[string]model.ClaudePhaseAssignment) ClaudeModelPickerState {
	merged := model.ClaudeDefaultAssignments()
	for key, value := range assignments {
		if _, role := merged[key]; !role || value.Valid() {
			merged[key] = value
		}
	}
	return ClaudeModelPickerState{CustomAssignments: merged, Mode: ClaudeModePhaseList}
}

func copyPhaseAssignments(m map[string]model.ClaudePhaseAssignment) map[string]model.ClaudePhaseAssignment {
	out := make(map[string]model.ClaudePhaseAssignment, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// HandleClaudeModelPickerNav processes a key press on the Claude model picker screen.
//
// On the role list, Enter on a role opens model selection, then supported
// effort selection; Enter on Confirm returns (true, assignments). Esc and the
// Back row return (false, nil) so the caller leaves the screen.
// Returns (true, nil) when handled but the screen should stay open.
func HandleClaudeModelPickerNav(
	key string,
	state *ClaudeModelPickerState,
	cursor int,
) (handled bool, assignments map[string]model.ClaudePhaseAssignment) {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return handleClaudeCustomModelSelectNav(key, state, cursor)
	case ClaudeModeEffortSelect:
		return handleClaudeCustomEffortSelectNav(key, state, cursor)
	default:
		return handleCustomPhaseNav(key, state, cursor)
	}
}

func handleCustomPhaseNav(
	key string,
	state *ClaudeModelPickerState,
	cursor int,
) (bool, map[string]model.ClaudePhaseAssignment) {
	if key != "enter" {
		return false, nil
	}
	if cursor < len(claudePhases) {
		state.SelectedPhase = claudePhases[cursor]
		state.Mode = ClaudeModeModelSelect
		return true, nil
	}
	if cursor == len(claudePhases) { // Confirm
		return true, copyPhaseAssignments(state.CustomAssignments)
	}
	return false, nil // Back: the caller leaves the screen.
}

func handleClaudeCustomModelSelectNav(
	key string,
	state *ClaudeModelPickerState,
	cursor int,
) (bool, map[string]model.ClaudePhaseAssignment) {
	switch key {
	case "esc":
		state.Mode = ClaudeModePhaseList
		return true, nil
	case "enter":
		if cursor >= len(claudeAliasOrder) {
			state.Mode = ClaudeModePhaseList
			return true, nil
		}
		phase := state.SelectedPhase
		assignment := state.CustomAssignments[phase]
		assignment.Model = claudeAliasOrder[cursor]
		if !model.ClaudeEffortAllowedForModel(assignment.Model, assignment.Effort) {
			assignment.Effort = model.ClaudeEffortDefault
		}
		state.CustomAssignments[phase] = assignment
		if len(model.ClaudeEffortsForModel(assignment.Model)) > 1 {
			state.Mode = ClaudeModeEffortSelect
		} else {
			state.Mode = ClaudeModePhaseList
		}
		return true, nil
	}
	return false, nil
}

func handleClaudeCustomEffortSelectNav(
	key string,
	state *ClaudeModelPickerState,
	cursor int,
) (bool, map[string]model.ClaudePhaseAssignment) {
	phase := state.SelectedPhase
	assignment := state.CustomAssignments[phase]
	levels := model.ClaudeEffortsForModel(assignment.Model)
	switch key {
	case "esc":
		state.Mode = ClaudeModeModelSelect
		return true, nil
	case "enter":
		if cursor >= len(levels) {
			state.Mode = ClaudeModeModelSelect
			return true, nil
		}
		assignment.Effort = levels[cursor]
		state.CustomAssignments[phase] = assignment
		state.Mode = ClaudeModePhaseList
		return true, nil
	}
	return false, nil
}

// RenderClaudeModelPicker renders the Claude model picker screen.
func RenderClaudeModelPicker(state ClaudeModelPickerState, cursor int, height ...int) string {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return renderCustomModelSelect(state, cursor)
	case ClaudeModeEffortSelect:
		return renderCustomEffortSelect(state, cursor)
	default:
		availableHeight := 0
		if len(height) > 0 {
			availableHeight = height[0]
		}
		return renderCustomPhaseList(state, cursor, availableHeight)
	}
}

func renderCustomPhaseList(state ClaudeModelPickerState, cursor, height int) string {
	// Keep the title, instruction, and help visible while following the cursor
	// through the phase and action rows on short terminals.
	start, end := 0, len(claudePhases)+2
	if height > 0 && height < end+6 {
		visible := height - 6
		if visible < 1 {
			visible = 1
		}
		start = cursor - visible + 1
		if start < 0 {
			start = 0
		}
		if start > end-visible {
			start = end - visible
		}
		if start < 0 {
			start = 0
		}
		end = start + visible
		if end > len(claudePhases)+2 {
			end = len(claudePhases) + 2
		}
	}
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Claude Model Assignments"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Select a role to choose its model, then choose a supported effort level."))
	b.WriteString("\n\n")

	for idx, phase := range claudePhases {
		if idx < start || idx >= end {
			continue
		}
		focused := idx == cursor
		assignment := state.CustomAssignments[phase]
		if !assignment.Model.Valid() {
			assignment = model.ClaudeDefaultAssignments()[phase]
		}
		if !model.ClaudeEffortAllowedForModel(assignment.Model, assignment.Effort) {
			assignment.Effort = model.ClaudeEffortDefault
		}

		label := fmt.Sprintf("%-20s %s %s", claudePhaseLabels[phase], aliasTag(assignment.Model), effortTag(assignment.Effort))

		if focused {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+label) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+label) + "\n")
		}
	}

	for idx, label := range []string{"Confirm", "← Back"} {
		row := len(claudePhases) + idx
		if row >= start && row < end {
			b.WriteString(renderOptions([]string{label}, cursor-row))
		}
	}
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: edit role / confirm • esc: back"))

	return b.String()
}

func renderCustomModelSelect(state ClaudeModelPickerState, cursor int) string {
	var b strings.Builder
	phase := state.SelectedPhase
	current := state.CustomAssignments[phase]
	b.WriteString(styles.TitleStyle.Render("Select Claude model"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(claudePhaseLabels[phase] + " — current " + string(current.Model)))
	b.WriteString("\n\n")
	for idx, alias := range claudeAliasOrder {
		focused := idx == cursor
		label := fmt.Sprintf("%-8s %s", alias, effortSummary(alias))
		if focused {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+label) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+label) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"← Back"}, cursor-len(claudeAliasOrder)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: select model • esc: back"))
	return b.String()
}

func renderCustomEffortSelect(state ClaudeModelPickerState, cursor int) string {
	var b strings.Builder
	phase := state.SelectedPhase
	assignment := state.CustomAssignments[phase]
	levels := model.ClaudeEffortsForModel(assignment.Model)
	b.WriteString(styles.TitleStyle.Render("Select Claude effort"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("%s — model %s", claudePhaseLabels[phase], assignment.Model)))
	b.WriteString("\n\n")
	for idx, effort := range levels {
		focused := idx == cursor
		label := effortLabel(effort)
		if focused {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+label) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+label) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"← Back"}, cursor-len(levels)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: select effort • esc: back to model"))
	return b.String()
}

func effortSummary(alias model.ClaudeModelAlias) string {
	levels := model.ClaudeEffortsForModel(alias)
	labels := make([]string, 0, len(levels))
	for _, level := range levels {
		labels = append(labels, effortLabel(level))
	}
	return strings.Join(labels, ", ")
}

func effortLabel(effort model.ClaudeEffort) string {
	if effort == model.ClaudeEffortDefault {
		return "default"
	}
	return string(effort)
}

// aliasTag returns a styled badge for the alias value.
func effortTag(effort model.ClaudeEffort) string {
	if effort == model.ClaudeEffortDefault {
		return styles.SubtextStyle.Render("[default]")
	}
	return styles.WarningStyle.Render("[" + string(effort) + "]")
}

func aliasTag(alias model.ClaudeModelAlias) string {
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

// ClaudeModelPickerOptionCount returns the number of navigable options for the screen.
// Used by model.go's optionCount() method.
func ClaudeModelPickerOptionCount(state ClaudeModelPickerState) int {
	switch state.Mode {
	case ClaudeModeModelSelect:
		return len(claudeAliasOrder) + 1 // aliases + Back
	case ClaudeModeEffortSelect:
		assignment := state.CustomAssignments[state.SelectedPhase]
		return len(model.ClaudeEffortsForModel(assignment.Model)) + 1 // efforts + Back
	default:
		return len(claudePhases) + 2 // phases + Confirm + Back
	}
}
