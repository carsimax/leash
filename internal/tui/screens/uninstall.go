package screens

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// UninstallModeOption is one entry of the uninstall mode list.
type UninstallModeOption struct {
	Mode        model.UninstallMode
	Label       string
	Description string
}

// UninstallEngramScopeOption is one Engram cleanup scope.
type UninstallEngramScopeOption struct {
	Scope       model.EngramUninstallScope
	Label       string
	Description string
}

// UninstallModeOptions returns the uninstall modes in display order.
func UninstallModeOptions() []UninstallModeOption {
	return []UninstallModeOption{
		{model.UninstallModePartial, "Partial Uninstall", "Select specific agents and components to remove"},
		{model.UninstallModeFull, "Full Uninstall", "Remove all lsh managed configuration from all agents"},
		{model.UninstallModeFullRemove, "Full Uninstall & Remove Binary", "Remove all configuration AND delete the lsh binary itself"},
		{model.UninstallModeCleanInstall, "Full Uninstall + Clean Install", "Remove all configuration, then re-sync all managed assets from scratch"},
	}
}

// UninstallAgentOptions returns the agents an uninstall can target.
func UninstallAgentOptions() []catalog.Agent {
	return catalog.AllAgents()
}

// UninstallComponentOptions returns the components an uninstall can remove.
func UninstallComponentOptions() []catalog.Component {
	return catalog.MVPComponents()
}

// engramScopeChoices are the scope rows shown when a project scope exists.
func engramScopeChoices() []UninstallEngramScopeOption {
	return []UninstallEngramScopeOption{
		{model.EngramUninstallScopeProject, "Project-only cleanup", "Delete only .engram/ in the current project"},
		{model.EngramUninstallScopeGlobal, "Global cleanup", "Remove global Engram MCP/system prompt integration"},
	}
}

// RenderUninstallMode renders the uninstall mode list.
func RenderUninstallMode(cursor int) string {
	modes := UninstallModeOptions()
	var view rows
	view.add(
		styles.TitleStyle.Render("Uninstall Mode Selection"),
		"",
		styles.SubtextStyle.Render("Choose how you want to uninstall lsh:"),
		"",
	)
	for i, option := range modes {
		view.add(optionRow(option.Label, i == cursor), styles.SubtextStyle.Render("  "+option.Description))
		if option.Mode == model.UninstallModeFullRemove {
			view.add(styles.ErrorStyle.Render("  ⚠ WARNING: This cannot be undone without reinstalling"))
		}
		view.add("")
	}
	view.add(optionRows([]string{"Back"}, cursor-len(modes))...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

// RenderUninstall renders the agent checklist of a partial uninstall.
func RenderUninstall(selected []model.AgentID, cursor int) string {
	agents := UninstallAgentOptions()
	var view rows
	view.add(uninstallChecklistHeader("Uninstall Managed Configs",
		"Select the agents whose lsh managed configuration should be removed.")...)
	for i, agent := range agents {
		view.addBlock(renderCheckbox(agent.Name, slices.Contains(selected, agent.ID), i == cursor))
	}
	view.add("")
	view.add(uninstallContinueRows(len(selected) > 0, "(select at least one agent)", cursor-len(agents))...)
	view.add("", styles.HelpStyle.Render("space: toggle • enter: confirm • esc: back"))
	return view.String()
}

// RenderUninstallComponents renders the component checklist of a partial
// uninstall.
func RenderUninstallComponents(selected []model.ComponentID, cursor int) string {
	components := UninstallComponentOptions()
	var view rows
	view.add(uninstallChecklistHeader("Uninstall Managed Components",
		"Select which lsh managed components should be removed from the selected agents.")...)
	for i, component := range components {
		view.addBlock(renderCheckbox(component.Name, slices.Contains(selected, component.ID), i == cursor))
		view.add(styles.SubtextStyle.Render("    " + component.Description))
	}
	view.add("")
	view.add(uninstallContinueRows(len(selected) > 0, "(select at least one component)", cursor-len(components))...)
	view.add("", styles.HelpStyle.Render("space: toggle • enter: continue • esc: back"))
	return view.String()
}

func uninstallChecklistHeader(title, instruction string) []string {
	return []string{
		styles.TitleStyle.Render(title),
		"",
		styles.HelpStyle.Render("Use j/k to move, space to toggle, enter to continue."),
		"",
		styles.SubtextStyle.Render(instruction),
		"",
	}
}

// uninstallContinueRows renders Continue and Back under a checklist. Without
// a selection Continue is greyed out and, when focused, says what is missing.
func uninstallContinueRows(hasSelection bool, hint string, cursor int) []string {
	if hasSelection {
		return optionRows([]string{"Continue", "Back"}, cursor)
	}
	disabled := styles.SubtextStyle.Render("  Continue")
	if cursor == 0 {
		disabled = styles.SelectedStyle.Render(styles.Cursor + styles.SubtextStyle.Render("Continue") + " " + styles.HelpStyle.Render(hint))
	}
	return append([]string{disabled}, optionRows([]string{"Back"}, cursor-1)...)
}

// RenderUninstallEngramScope renders the Engram cleanup scope choice. Without
// a project scope there is nothing to choose and only the actions are shown.
func RenderUninstallEngramScope(engramProjectScopeAvailable bool, selectedEngramScope model.EngramUninstallScope, cursor int) string {
	var view rows
	view.add(
		styles.TitleStyle.Render("Uninstall Scope Selection"),
		"",
		styles.HelpStyle.Render("Use j/k to move, space to toggle/select, enter to continue."),
		"",
	)
	choices := 0
	if engramProjectScopeAvailable {
		view.add(styles.SubtextStyle.Render("Select Engram cleanup scope:"))
		for i, choice := range engramScopeChoices() {
			view.addBlock(renderCheckbox(choice.Label, selectedEngramScope == choice.Scope, i == cursor))
			view.add(styles.SubtextStyle.Render("    " + choice.Description))
			choices++
		}
	}
	view.add("")
	view.add(optionRows([]string{"Continue", "Back"}, cursor-choices)...)
	view.add("", styles.HelpStyle.Render("space: toggle/select • enter: continue • esc: back"))
	return view.String()
}

// RenderUninstallConfirm renders what an uninstall will remove and asks
// before running it.
func RenderUninstallConfirm(mode model.UninstallMode, selected []model.AgentID, components []model.ComponentID,
	engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, cursor int,
	operationRunning bool, spinnerFrame int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Confirm Uninstall"), "")
	if operationRunning {
		view.add(spinnerRow(spinnerFrame, "Removing managed configuration..."), "", styles.HelpStyle.Render("Please wait..."))
		return view.String()
	}
	if mode == model.UninstallModePartial && len(selected) == 0 {
		view.add(styles.WarningStyle.Render("No agents selected."), "", styles.HelpStyle.Render("enter: back • esc: back"))
		return view.String()
	}

	view.add(uninstallModeRows(mode, selected, components)...)
	if slices.Contains(components, model.ComponentEngram) {
		view.add("", styles.SubtextStyle.Render("Engram cleanup scope:"))
		if projectScope(engramScope, engramProjectScopeAvailable) {
			view.add(
				styles.UnselectedStyle.Render("  • Project-only"),
				styles.SubtextStyle.Render("  • Deletes .engram/ in the current project only"),
			)
		} else {
			view.add(
				styles.UnselectedStyle.Render("  • Global"),
				styles.SubtextStyle.Render("  • Removes global Engram MCP/system prompt configuration"),
			)
		}
	}
	view.add("")
	if mode == model.UninstallModeFull || mode == model.UninstallModeFullRemove || slices.Contains(components, model.ComponentSkills) {
		view.add(
			styles.WarningStyle.Render("⚠ Workspace Assets Warning:"),
			styles.SubtextStyle.Render("  Removing Skills will delete workspace-scoped files like:"),
			styles.SubtextStyle.Render("  • .engram/ (persistent memory context)"),
			styles.SubtextStyle.Render("  • Skills directories"),
			"",
			styles.ErrorStyle.Render("  If you commit these deletions, ALL collaborators will lose this context!"),
			"",
		)
	}
	view.add(styles.WarningStyle.Render("A backup snapshot will be created before any file is modified."), "")
	view.add(optionRows([]string{"Uninstall", "Cancel"}, cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

// projectScope reports whether the Engram cleanup is limited to the project.
func projectScope(scope model.EngramUninstallScope, projectScopeAvailable bool) bool {
	return scope == model.EngramUninstallScopeProject && projectScopeAvailable
}

func uninstallModeRows(mode model.UninstallMode, selected []model.AgentID, components []model.ComponentID) []string {
	everything := styles.UnselectedStyle.Render("This will remove all lsh managed configuration from all agents")
	switch mode {
	case model.UninstallModePartial:
		out := []string{styles.SubtextStyle.Render("Mode: Partial Uninstall"), "", styles.SubtextStyle.Render("Agents:")}
		for _, id := range selected {
			out = append(out, styles.UnselectedStyle.Render("  • "+agentName(id)))
		}
		out = append(out, "", styles.SubtextStyle.Render("Components:"))
		for _, id := range components {
			out = append(out, styles.UnselectedStyle.Render("  • "+componentName(id)))
		}
		return out
	case model.UninstallModeFull:
		return []string{
			styles.SubtextStyle.Render("Mode: Full Uninstall"),
			"",
			styles.UnselectedStyle.Render("This will remove all lsh managed configuration from all supported agents."),
		}
	case model.UninstallModeFullRemove:
		return []string{
			styles.ErrorStyle.Render("Mode: Full Uninstall & Remove Binary"),
			"",
			everything,
			styles.ErrorStyle.Render("AND delete the lsh binary itself."),
			"",
			styles.ErrorStyle.Render("⚠ WARNING: This action cannot be undone without reinstalling!"),
		}
	case model.UninstallModeCleanInstall:
		return []string{
			styles.SuccessStyle.Render("Mode: Full Uninstall + Clean Install"),
			"",
			everything,
			styles.SuccessStyle.Render("and immediately re-sync all managed assets from scratch."),
			"",
			styles.SubtextStyle.Render("Use this to fix broken configurations or reset to a clean state."),
		}
	default:
		return nil
	}
}

// agentName is the catalog name of an agent, or its ID when unknown.
func agentName(id model.AgentID) string {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == id {
			return agent.Name
		}
	}
	return string(id)
}

// componentName is the catalog name of a component, or its ID when unknown.
func componentName(id model.ComponentID) string {
	for _, component := range catalog.MVPComponents() {
		if component.ID == id {
			return component.Name
		}
	}
	return string(id)
}

// RenderUninstallResult renders the outcome of an uninstall.
func RenderUninstallResult(result componentuninstall.Result, err error, mode model.UninstallMode,
	engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, syncFiles []string, syncErr error) string {
	var view rows
	view.add(styles.TitleStyle.Render("Uninstall Result"), "")
	if err != nil {
		view.add(uninstallFailureRows(result, err)...)
	} else {
		view.add(uninstallSuccessRows(result)...)
		view.add(manualCleanupRows(result.ManualActions)...)
		if removedEngram(result) {
			scope := "Engram scope: Global (MCP/system prompt integration removed)"
			if projectScope(engramScope, engramProjectScopeAvailable) {
				scope = "Engram scope: Project-only (.engram/ removed from current workspace)"
			}
			view.add("", styles.UnselectedStyle.Render(scope))
		}
		if mode == model.UninstallModeCleanInstall {
			view.add(cleanInstallRows(syncFiles, syncErr)...)
		}
	}
	view.add("", styles.HelpStyle.Render(returnKeys))
	return view.String()
}

func uninstallFailureRows(result componentuninstall.Result, err error) []string {
	out := []string{
		styles.ErrorStyle.Render("✗ Uninstall failed"),
		"",
		styles.HeadingStyle.Render("Error:"),
		styles.ErrorStyle.Render("  " + err.Error()),
		"",
	}
	if result.Manifest.ID != "" {
		out = append(out,
			styles.SubtextStyle.Render("Backup created before failure: ")+styles.SelectedStyle.Render(result.Manifest.ID),
			styles.SubtextStyle.Render(result.Manifest.DisplayLabel()),
		)
	} else {
		// Without a backup the screen has always kept an empty row here.
		out = append(out, "")
	}
	return append(out, manualCleanupRows(result.ManualActions)...)
}

func uninstallSuccessRows(result componentuninstall.Result) []string {
	out := []string{styles.SuccessStyle.Render("✓ Uninstall complete"), ""}
	if result.Manifest.ID != "" {
		out = append(out,
			styles.SubtextStyle.Render("Backup: ")+styles.SelectedStyle.Render(result.Manifest.ID),
			styles.SubtextStyle.Render(result.Manifest.DisplayLabel()),
			"",
		)
	}
	out = append(out,
		styles.UnselectedStyle.Render(fmt.Sprintf("Rewritten files: %d", len(result.ChangedFiles))),
		styles.UnselectedStyle.Render(fmt.Sprintf("Deleted files: %d", len(result.RemovedFiles))),
		styles.UnselectedStyle.Render(fmt.Sprintf("Deleted directories: %d", len(result.RemovedDirectories))),
	)
	if len(result.AgentsRemovedFromState) > 0 {
		names := make([]string, 0, len(result.AgentsRemovedFromState))
		for _, id := range result.AgentsRemovedFromState {
			names = append(names, agentName(id))
		}
		out = append(out, styles.UnselectedStyle.Render("Updated state.json: "+strings.Join(names, ", ")))
	}
	return out
}

func manualCleanupRows(actions []string) []string {
	if len(actions) == 0 {
		return nil
	}
	out := []string{"", styles.WarningStyle.Render("Manual cleanup required:")}
	for _, action := range actions {
		out = append(out, styles.UnselectedStyle.Render("  • "+action))
	}
	return out
}

// removedEngram reports whether the uninstall touched Engram files. The match
// is a plain substring test on the paths.
func removedEngram(result componentuninstall.Result) bool {
	mentions := func(paths []string, part string) bool {
		return slices.ContainsFunc(paths, func(path string) bool { return strings.Contains(path, part) })
	}
	return mentions(result.ChangedFiles, "engram") || mentions(result.RemovedFiles, "engram") ||
		mentions(result.RemovedDirectories, ".engram")
}

func cleanInstallRows(syncFiles []string, syncErr error) []string {
	if syncErr != nil {
		return []string{
			"",
			styles.ErrorStyle.Render("✗ Clean install sync failed"),
			styles.ErrorStyle.Render("  " + syncErr.Error()),
			"",
			styles.WarningStyle.Render("You can run 'lsh sync' manually to retry."),
		}
	}
	return []string{
		"",
		styles.SuccessStyle.Render("✓ Clean install sync complete"),
		styles.UnselectedStyle.Render(fmt.Sprintf("Synced files: %d", len(syncFiles))),
	}
}
