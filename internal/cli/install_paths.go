package cli

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/permissions"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

// installBackupTargets lists, sorted and once each, every path an install
// may write or remove.
func installBackupTargets(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, resolved planner.ResolvedPlan, claudeModules bool) ([]string, error) {
	adapters := resolveAdapters(resolved.Agents)
	set := map[string]struct{}{}
	add := func(paths ...string) {
		for _, path := range paths {
			if path != "" {
				set[path] = struct{}{}
			}
		}
	}

	for _, component := range resolved.OrderedComponents {
		if component == model.ComponentSDD {
			continue
		}
		add(componentPathsWithWorkspaceScoped(homeDir, workspaceDir, scope, selection, adapters, component)...)
		add(claudePromptMigrationBackupTargets(homeDir, scope, adapters, component)...)
		if component == model.ComponentPersona {
			add(personaOutputStyleBackupTargets(homeDir, workspaceDir, scope, selection, adapters)...)
		}
	}
	add(routingGuidancePathsWithClaudeModules(homeDir, workspaceDir, scope, adapters, claudeModules)...)
	for _, adapter := range adapters {
		if adapter.Agent() == model.AgentClaudeCode {
			add(adapter.SettingsPath(ResolveAgentConfigDir(scope, homeDir, workspaceDir)))
		}
	}
	add(nativeReviewBackupTargets(homeDir, workspaceDir, scope, adapters)...)

	skillPaths, err := adapterSkillBackupTargets(homeDir, workspaceDir, scope, selection, resolved, adapters)
	if err != nil {
		return nil, err
	}
	add(skillPaths...)

	compatibilityPaths, err := compatibilitySkillBackupTargets(homeDir, selection, resolved)
	if err != nil {
		return nil, err
	}
	add(compatibilityPaths...)

	if selection.HasCommunityTool(model.CommunityToolCodeGraph) {
		add(communitytool.CodeGraphManagedPaths(homeDir)...)
	}

	targets := make([]string, 0, len(set))
	for path := range set {
		targets = append(targets, path)
	}
	slices.Sort(targets)
	return targets, nil
}

func personaOutputStyleBackupTargets(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) []string {
	plan := persona.ResourcePlanFor(selection.Persona)
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsOutputStyles() {
			continue
		}
		dir := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		paths = append(paths, plan.OutputStylePaths(adapter.OutputStyleDir(dir)).Backup...)
	}
	return paths
}

// nativeReviewBackupTargets lists the native review agents, their ledger,
// and in the global scope the themes and the status line.
func nativeReviewBackupTargets(homeDir, workspaceDir string, scope InstallScope, adapters []agents.Adapter) []string {
	var paths []string
	for _, adapter := range adapters {
		names := reviewassets.NativeAgentFileNames(adapter.Agent())
		if len(names) == 0 {
			continue
		}
		target := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		dir := adapter.SubAgentsDir(target)
		paths = append(paths, filepath.Join(dir, reviewassets.OwnershipLedgerFilename))
		for _, name := range names {
			paths = append(paths, filepath.Join(dir, name))
		}
		if scope != ScopeGlobal {
			continue
		}
		themesDir := reviewassets.ThemesDir(adapter, target)
		for _, name := range reviewassets.ThemeFileNames(adapter.Agent()) {
			paths = append(paths, filepath.Join(themesDir, name))
		}
		if reviewassets.StatusLineSupported(adapter.Agent()) {
			paths = append(paths, reviewassets.StatusLineScriptPath(adapter, homeDir), adapter.SettingsPath(homeDir))
		}
	}
	return paths
}

// adapterSkillBackupTargets lists the skill directories and support files
// the skills component writes.
func adapterSkillBackupTargets(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, resolved planner.ResolvedPlan, adapters []agents.Adapter) ([]string, error) {
	if !containsComponent(resolved.OrderedComponents, model.ComponentSkills) {
		return nil, nil
	}
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsSkills() {
			continue
		}
		target := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		skillDir := adapter.SkillsDir(target)
		if skillDir == "" {
			continue
		}
		ordinary, err := skills.DirectoryPaths(skillDir, selectedSkillIDs(selection), "")
		if err != nil {
			return nil, fmt.Errorf("enumerate %s skill backup targets: %w", adapter.Agent(), err)
		}
		paths = append(paths, ordinary...)
		support, err := skillSupportBackupTargets(target, adapter, selection)
		if err != nil {
			return nil, err
		}
		paths = append(paths, support...)
	}
	return paths, nil
}

// compatibilitySkillBackupTargets lists the files the compatibility skills
// refresh may change, when the user has the shared skills directory.
func compatibilitySkillBackupTargets(homeDir string, selection model.Selection, resolved planner.ResolvedPlan) ([]string, error) {
	if !needsCompatibilitySkillsRefresh(resolved.OrderedComponents) {
		return nil, nil
	}
	dir, exists, err := compatibilitySkillsDir(homeDir)
	if err != nil || !exists {
		return nil, err
	}
	return compatibilitySkillFiles(dir, resolved.OrderedComponents, selection)
}

// skillSupportBackupTargets lists the shared support files of the skills
// directory under targetDir, the retired ones included.
func skillSupportBackupTargets(targetDir string, adapter agents.Adapter, selection model.Selection) ([]string, error) {
	paths, err := skills.SupportFilePaths(targetDir, adapter, selectedSkillIDs(selection))
	if err != nil {
		return nil, fmt.Errorf("enumerate %s skill support backup targets: %w", adapter.Agent(), err)
	}
	if adapter.SupportsSkills() {
		if skillDir := adapter.SkillsDir(targetDir); skillDir != "" {
			paths = append(paths, skills.RetiredSharedReferencePaths(skillDir)...)
		}
	}
	return paths, nil
}

// componentInjectionDirScoped is the directory a component writes into for
// adapter in scope.
func componentInjectionDirScoped(homeDir, workspaceDir string, scope InstallScope, _ agents.Adapter) string {
	return ResolveAgentConfigDir(scope, homeDir, workspaceDir)
}

// routingGuidanceDir is the directory routing guidance is written into.
func routingGuidanceDir(homeDir, workspaceDir string, scope InstallScope, adapter agents.Adapter) string {
	return componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
}

// componentPathDirScoped is the root a component's declared paths are
// resolved against: the scoped config directory for the components that
// follow the scope, the home for the others.
func componentPathDirScoped(homeDir, workspaceDir string, scope InstallScope, adapter agents.Adapter, component model.ComponentID) string {
	switch component {
	case model.ComponentEngram, model.ComponentSDD, model.ComponentPersona, model.ComponentSkills:
		return componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
	default:
		return homeDir
	}
}

// claudeRulesDelivery reports whether guidance reaches adapter as rule files
// instead of prompt sections: Claude Code in the global scope.
func claudeRulesDelivery(adapter agents.Adapter, scope InstallScope) bool {
	return scope == ScopeGlobal && adapter.Agent() == model.AgentClaudeCode
}

// claudePromptMigrationBackupTargets lists the prompt file the rule delivery
// migrates blocks out of, for the components that used to write there.
func claudePromptMigrationBackupTargets(homeDir string, scope InstallScope, adapters []agents.Adapter, component model.ComponentID) []string {
	if component != model.ComponentEngram && component != model.ComponentPersona {
		return nil
	}
	var paths []string
	for _, adapter := range adapters {
		if claudeRulesDelivery(adapter, scope) && adapter.SupportsSystemPrompt() {
			paths = append(paths, adapter.SystemPromptFile(homeDir))
		}
	}
	return paths
}

// componentPathsWithWorkspaceScoped declares the files a component writes;
// backup and verification both use it.
func componentPathsWithWorkspaceScoped(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter, component model.ComponentID) []string {
	var paths []string
	for _, adapter := range adapters {
		dir := componentPathDirScoped(homeDir, workspaceDir, scope, adapter, component)
		switch component {
		case model.ComponentEngram:
			paths = append(paths, engramComponentPaths(homeDir, dir, scope, adapter)...)
		case model.ComponentSkills:
			paths = append(paths, skillComponentPaths(dir, adapter, selection)...)
		case model.ComponentPersona:
			paths = append(paths, personaComponentPaths(dir, scope, adapter, selection)...)
		case model.ComponentPermission:
			if path := permissions.TargetPath(homeDir, adapter); path != "" {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func engramComponentPaths(homeDir, dir string, scope InstallScope, adapter agents.Adapter) []string {
	var paths []string
	if adapter.MCPStrategy() == model.StrategySeparateMCPFiles {
		if scope == ScopeGlobal && adapter.Agent() == model.AgentClaudeCode {
			paths = append(paths, claude.UserConfigPath(homeDir))
		} else if path := adapter.MCPConfigPath(dir, "engram"); path != "" {
			paths = append(paths, path)
		}
	}
	switch {
	case claudeRulesDelivery(adapter, scope):
		paths = append(paths, claude.RulePath(dir, claude.RuleEngram))
	case adapter.SystemPromptStrategy() == model.StrategyMarkdownSections:
		if path := adapter.SystemPromptFile(dir); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func skillComponentPaths(dir string, adapter agents.Adapter, selection model.Selection) []string {
	selected := selectedSkillIDs(selection)
	var paths []string
	for _, id := range selected {
		if skills.IsSDDSkill(id) {
			continue
		}
		if path := skills.SkillPathForAgent(dir, adapter, id); path != "" {
			paths = append(paths, path)
		}
	}
	if len(selected) > 0 {
		if support, err := skills.SupportFilePaths(dir, adapter, selected); err == nil {
			paths = append(paths, support...)
		}
	}
	return paths
}

func personaComponentPaths(dir string, scope InstallScope, adapter agents.Adapter, selection model.Selection) []string {
	if !adapter.SupportsSystemPrompt() {
		return nil
	}
	var paths []string
	switch {
	case claudeRulesDelivery(adapter, scope):
		paths = append(paths, claude.RulePath(dir, claude.RuleCommits))
	case adapter.SystemPromptStrategy() == model.StrategyMarkdownSections:
		paths = append(paths, adapter.SystemPromptFile(dir))
	}
	if adapter.SupportsOutputStyles() {
		style := persona.ResourcePlanFor(selection.Persona).OutputStylePaths(adapter.OutputStyleDir(dir))
		if style.Write != "" {
			paths = append(paths, style.Write)
			if settings := adapter.SettingsPath(dir); settings != "" {
				paths = append(paths, settings)
			}
		}
	}
	return paths
}

// routingGuidancePaths lists the files routing guidance may change.
func routingGuidancePaths(homeDir, workspaceDir string, scope InstallScope, adapters []agents.Adapter) []string {
	return routingGuidancePathsWithClaudeModules(homeDir, workspaceDir, scope, adapters, false)
}

// routingGuidancePathsWithClaudeModules lists, per adapter with a system
// prompt, the paths the routing injector reports. An adapter whose options or
// paths cannot be resolved contributes nothing.
func routingGuidancePathsWithClaudeModules(homeDir, workspaceDir string, scope InstallScope, adapters []agents.Adapter, claudeModules bool) []string {
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsSystemPrompt() {
			continue
		}
		options, err := scopedRoutingGuidanceOptions(homeDir, workspaceDir, scope, adapter, claudeModules)
		if err != nil {
			continue
		}
		routing, err := agentguidance.RoutingPathsWithOptions(routingGuidanceDir(homeDir, workspaceDir, scope, adapter), adapter.Agent(), options)
		if err != nil {
			continue
		}
		paths = append(paths, routing...)
	}
	return paths
}

// routingGuidanceOptions are the routing options every delivery shares.
func routingGuidanceOptions(_, _ string, _ agents.Adapter) agentguidance.RoutingOptions {
	return agentguidance.RoutingOptions{ReviewContract: routingReviewContract}
}

// scopedRoutingGuidanceOptions adds the global Claude rules delivery, which
// is always on in the global scope whatever the module opt-in says.
func scopedRoutingGuidanceOptions(homeDir, workspaceDir string, scope InstallScope, adapter agents.Adapter, _ bool) (agentguidance.RoutingOptions, error) {
	options := routingGuidanceOptions(homeDir, workspaceDir, adapter)
	if scope == ScopeGlobal && adapter.Agent() == model.AgentClaudeCode {
		if _, err := agentguidance.ClaudeGlobalModulePaths(homeDir); err != nil {
			return agentguidance.RoutingOptions{}, fmt.Errorf("detect installed Claude module pilot: %w", err)
		}
		options.ClaudeGlobalModules = true
	}
	return options, nil
}

// selectedSkillIDs returns the selection's skills the catalog still knows
// (nil when none survive), or the default skills when it names none.
func selectedSkillIDs(selection model.Selection) []model.SkillID {
	if len(selection.Skills) == 0 {
		return skills.DefaultSkills()
	}
	known := map[model.SkillID]bool{}
	for _, skill := range catalog.MVPSkills() {
		known[skill.ID] = true
	}
	var ids []model.SkillID
	for _, id := range selection.Skills {
		if known[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// resolveAdapters returns the adapters of ids, skipping IDs without one.
func resolveAdapters(ids []model.AgentID) []agents.Adapter {
	adapters := make([]agents.Adapter, 0, len(ids))
	for _, id := range ids {
		adapter, err := agents.NewAdapter(id)
		if err != nil {
			continue
		}
		adapters = append(adapters, adapter)
	}
	return adapters
}

func nativeReviewAgentSupported(agent model.AgentID) bool {
	return reviewassets.NativeAgentsSupported(agent)
}

func containsAgent(ids []model.AgentID, want model.AgentID) bool {
	return slices.Contains(ids, want)
}

func containsComponent(ids []model.ComponentID, want model.ComponentID) bool {
	return slices.Contains(ids, want)
}

func agentIDsToStrings(ids []model.AgentID) []string {
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, string(id))
	}
	return values
}

// communityToolIDsToStrings converts the selected tools for the state; nil
// stays nil.
func communityToolIDsToStrings(ids []model.CommunityToolID) []string {
	if ids == nil {
		return nil
	}
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, string(id))
	}
	return values
}
