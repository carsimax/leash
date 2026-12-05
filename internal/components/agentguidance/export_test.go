package agentguidance

import "github.com/gentleman-programming/gentle-ai/v5/internal/model"

// Test-only seams. Production callers always pass the review contract source
// explicitly through RoutingOptions.ReviewContract / RenderOrchestratorWithSource;
// these helpers let tests render with the package-level fallback.

// SetReviewContractSource sets the package-level fallback used only when a
// caller supplies no source of its own. Production callers pass the source
// explicitly (RoutingOptions.ReviewContract); the fallback exists so tests can
// render with RoutingOptions{} after wiring it once in TestMain.
func SetReviewContractSource(source ReviewContractSource) {
	reviewContractMu.Lock()
	defer reviewContractMu.Unlock()
	reviewContractSource = source
}

// InstallLegacyClaudeModules lays down the orchestrator module files and
// ledger that an install made before the rules and skills delivery left under
// configDir/lsh/orchestrator, keyed by module file name.
func InstallLegacyClaudeModules(configDir string, files map[string]string) error {
	desired := map[string][]byte{}
	for name, content := range files {
		desired[name] = []byte(content)
	}
	plan, err := prepareDesiredOrchestratorModules(configDir, desired, func(string) {})
	if err != nil {
		return err
	}
	if err := plan.stage(); err != nil {
		return err
	}
	return plan.finalize()
}

// AuthoredClaudeGlobalFiles returns the user-global delivery with the
// behavior anchors kept, keyed like the installed tree (rules/<name>,
// skills/<name>/SKILL.md).
func AuthoredClaudeGlobalFiles(options RoutingOptions) (map[string]string, error) {
	renderer, err := newPromptRenderer(model.AgentClaudeCode, options)
	if err != nil {
		return nil, err
	}
	renderer.keepAnchors = true
	files, err := buildClaudeGlobalFiles(renderer)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, rule := range files.rules {
		out["rules/"+rule.name] = rule.content
	}
	for _, skill := range files.skills {
		out["skills/"+skill.name+"/SKILL.md"] = skill.content
	}
	return out, nil
}
