package agentguidance

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// These tests cover the single-file delivery and the renderer: where the
// managed sections land, what survives around them and what is refused. None
// of them reads the prose.

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return string(data)
}

func TestRDDRuntimeSetMatchesReviewTransportManifest(t *testing.T) {
	t.Parallel()
	for _, agent := range catalog.AllAgents() {
		manifest, err := capabilitymanifest.ForAgent(agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := model.SupportsReceiptDrivenDevelopment(agent.ID), manifest.Advertises(capabilitymanifest.ContractReviewTransportV1); got != want {
			t.Errorf("SupportsReceiptDrivenDevelopment(%q) = %v, but the capability manifest advertises review transport = %v", agent.ID, got, want)
		}
	}
}

func TestInjectRoutingWritesTwoManagedSectionsInOrder(t *testing.T) {
	t.Parallel()
	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()
			targetDir := t.TempDir()
			result, err := InjectRoutingWithOptions(targetDir, agent.ID, RoutingOptions{})
			if err != nil || !result.Changed || len(result.Files) != 1 {
				t.Fatalf("InjectRouting(%q) = %+v, %v; want one changed file", agent.ID, result, err)
			}
			if path := result.Files[0]; !filepath.IsAbs(path) || !strings.HasPrefix(path, targetDir) {
				t.Fatalf("InjectRouting(%q) wrote outside the target dir: %q", agent.ID, path)
			}
			prompt := readFile(t, result.Files[0])

			orchestrator, routing, err := renderPromptSections(agent.ID, RoutingOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(prompt, strings.TrimSpace(orchestrator)); got != 1 {
				t.Errorf("prompt carries the orchestrator section %d times, want 1", got)
			}
			if got := strings.Count(prompt, strings.TrimSpace(routing)); got != 1 {
				t.Errorf("prompt carries the routing section %d times, want 1", got)
			}
			var at []int
			for _, marker := range []string{
				managedOpenMarker(OrchestratorSectionID), managedCloseMarker(OrchestratorSectionID),
				managedOpenMarker(RoutingSectionID), managedOpenMarker("remote-authorization"),
				managedCloseMarker("remote-authorization"), managedCloseMarker(RoutingSectionID),
			} {
				if strings.Count(prompt, marker) != 1 {
					t.Fatalf("marker %s appears %d times, want 1", marker, strings.Count(prompt, marker))
				}
				at = append(at, strings.Index(prompt, marker))
			}
			for i := 1; i < len(at); i++ {
				if at[i] < at[i-1] {
					t.Fatalf("managed markers are out of order: %v", at)
				}
			}
			if strings.Contains(prompt, "<!-- lsh:sdd-orchestrator -->") {
				t.Error("prompt carries the retired sdd-orchestrator marker")
			}
		})
	}
}

// TestInjectRoutingStaysContainedUnderHostileEnvironment pins containment
// against ambient config-redirection environment: an adapter that resolves
// paths from the environment instead of the passed installation root would
// write guidance into the real user config.
//
// No t.Parallel here: t.Setenv is process-wide and forbids it.
func TestInjectRoutingStaysContainedUnderHostileEnvironment(t *testing.T) {
	hostile := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(hostile, "xdg"))
	t.Setenv("APPDATA", filepath.Join(hostile, "AppData", "Roaming"))

	for _, agent := range catalog.AllAgents() {
		for _, options := range []RoutingOptions{{}, {ClaudeGlobalModules: true}} {
			targetDir := t.TempDir()
			declared, err := RoutingPathsWithOptions(targetDir, agent.ID, options)
			if err != nil {
				t.Fatalf("RoutingPathsWithOptions(%q) error = %v", agent.ID, err)
			}
			result, err := InjectRoutingWithOptions(targetDir, agent.ID, options)
			if err != nil || !result.Changed {
				t.Fatalf("InjectRouting(%q) = %+v, %v", agent.ID, result, err)
			}
			for _, path := range append(declared, result.Files...) {
				if !strings.HasPrefix(path, targetDir) {
					t.Fatalf("%q reaches outside the target dir: %q", agent.ID, path)
				}
			}
			if entries, err := os.ReadDir(hostile); err != nil || len(entries) != 0 {
				t.Fatalf("InjectRouting(%q) created %d entries under the hostile config root (%v)", agent.ID, len(entries), err)
			}
		}
	}
}

func TestInjectRoutingPreservesUnmanagedUserContent(t *testing.T) {
	t.Parallel()
	targetDir := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	path := adapter.SystemPromptFile(targetDir)
	const (
		above = "# My own prompt\n\nHand-written rules that must survive.\n"
		below = "\n## My trailing notes\n\nAlso hand-written.\n"
	)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(above), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := InjectRoutingWithOptions(targetDir, model.AgentClaudeCode, RoutingOptions{})
	if err != nil || len(result.Files) != 1 || result.Files[0] != path {
		t.Fatalf("InjectRouting = %+v, %v; want exactly %s", result, err, path)
	}

	// Append unmanaged content after the closing marker, then re-inject: the
	// content above and below the managed blocks survives verbatim.
	if err := os.WriteFile(path, []byte(readFile(t, path)+below), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := InjectRoutingWithOptions(targetDir, model.AgentClaudeCode, RoutingOptions{})
	if err != nil || again.Changed {
		t.Fatalf("re-injecting identical guidance = %+v, %v; want no change", again, err)
	}
	final := readFile(t, path)
	if !strings.HasPrefix(final, above) || !strings.HasSuffix(final, below) {
		t.Fatalf("unmanaged content around the managed blocks was altered:\n%s", final)
	}
}

func TestInjectRoutingRejectsUnregisteredAgent(t *testing.T) {
	t.Parallel()
	targetDir := t.TempDir()
	result, err := InjectRoutingWithOptions(targetDir, model.AgentID("totally-unregistered-agent"), RoutingOptions{})
	if !errors.Is(err, capabilitymanifest.ErrUnsupportedAgent) {
		t.Fatalf("InjectRouting error = %v, want it to wrap ErrUnsupportedAgent", err)
	}
	if result.Changed || len(result.Files) != 0 {
		t.Fatalf("InjectRouting reported work for an unregistered agent: %+v", result)
	}
	if entries, err := os.ReadDir(targetDir); err != nil || len(entries) != 0 {
		t.Fatalf("InjectRouting wrote %d entries for an unregistered agent (%v)", len(entries), err)
	}
	if rendered, err := RenderOrchestratorWithSource(model.AgentID("totally-unregistered-agent"), fakeModuleContract); err == nil || rendered != "" {
		t.Fatalf("RenderOrchestratorWithSource rendered %q for an unregistered agent (%v)", rendered, err)
	}
}

func TestInjectRoutingRejectsBlankTargetDir(t *testing.T) {
	t.Parallel()
	if result, err := InjectRoutingWithOptions("   ", model.AgentClaudeCode, RoutingOptions{}); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("InjectRouting = %+v, %v; want ErrInvalidTarget", result, err)
	}
}

func TestRemoteAuthorizationSectionPreservesUserText(t *testing.T) {
	const personal = "Personal instructions: do not deploy.\n"
	first := InjectRemoteAuthorization(personal)
	if !strings.HasPrefix(first, personal) || InjectRemoteAuthorization(first) != first {
		t.Fatal("section projection lost user text or was not idempotent")
	}
	_, routing, err := renderPromptSections(model.AgentClaudeCode, RoutingOptions{})
	if err != nil || strings.Contains(routing, "remote-authorization") {
		t.Fatalf("the routing section carries the remote boundary before it is nested (%v)", err)
	}
}

// Not parallel: it swaps the package-level contract source and restores it
// before any parallel test resumes.
func TestRenderOrchestratorFailsClosedWithoutReviewContractSource(t *testing.T) {
	swapPackageReviewContractSource(t, nil)
	if _, err := RenderOrchestratorWithSource(model.AgentClaudeCode, nil); !errors.Is(err, ErrMissingReviewContract) {
		t.Fatalf("RenderOrchestratorWithSource error = %v, want ErrMissingReviewContract", err)
	}
	empty := func(model.AgentID) (ReviewContract, error) { return ReviewContract{}, nil }
	if _, err := RenderOrchestratorWithSource(model.AgentClaudeCode, empty); !errors.Is(err, ErrMissingReviewContract) {
		t.Fatalf("an empty contract rendered: %v", err)
	}
}

// --- renderer ----------------------------------------------------------------

func TestRenderFailsOnAPlaceholderNothingResolves(t *testing.T) {
	renderer := promptRenderer{values: strings.NewReplacer("{{LSH_RUNTIME_AGENT_ID}}", "claude-code")}
	if content, err := renderer.render("rules/lsh-odd.md"); err == nil || content != "" {
		t.Fatalf("a rule with unresolved budget placeholders rendered (%d bytes, %v)", len(content), err)
	}
	if _, err := renderer.render("rules/no-such-rule.md"); err == nil {
		t.Fatal("a missing asset rendered")
	}
}

func TestRenderResolvesEveryValueFromItsSource(t *testing.T) {
	options := RoutingOptions{
		ReviewContract:         fakeModuleContract,
		ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: model.ClaudeModelSonnet, Effort: model.ClaudeEffortLow}},
	}
	renderer, err := newPromptRenderer(model.AgentClaudeCode, options)
	if err != nil {
		t.Fatal(err)
	}
	contract, _ := fakeModuleContract(model.AgentClaudeCode)
	for name, want := range map[string]string{
		"skills/lsh-review-lifecycle.md":  contract.BeforeStopCodes,
		"skills/lsh-review-stop-codes.md": contract.StopCodes,
		"skills/lsh-writer-handoff.md":    model.RenderClaudeODDAssignments(nil, options.ClaudePhaseAssignments),
		"rules/lsh-orchestrator.md":       "--agent " + string(model.AgentClaudeCode),
	} {
		content, err := renderer.render(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(content, want) {
			t.Errorf("%s does not carry %q", name, want)
		}
		if behaviorAnchor.MatchString(content) {
			t.Errorf("%s keeps a behavior anchor", name)
		}
	}
	lifecycle, _ := renderer.render("skills/lsh-review-lifecycle.md")
	if !strings.Contains(lifecycle, contract.AfterStopCodes) || strings.Contains(lifecycle, contract.StopCodes) {
		t.Error("the lifecycle skill must carry the contract around its stop codes, not the stop codes")
	}
}

func TestSkillBodyEnforcesFrontmatterAndBudgets(t *testing.T) {
	valid := "---\nname: lsh-x\ndescription: \"When x.\"\n---\n\nBody.\n"
	if body, err := skillBody("lsh-x", valid); err != nil || body != "Body.\n" {
		t.Fatalf("skillBody = %q, %v", body, err)
	}
	for name, content := range map[string]string{
		"another skill's name": strings.Replace(valid, "lsh-x", "lsh-y", 1),
		"no frontmatter":       "Body.\n",
		"unquoted description": strings.Replace(valid, `"When x."`, "When x.", 1),
		"empty description":    strings.Replace(valid, "When x.", " ", 1),
		"long description":     strings.Replace(valid, "When x.", strings.Repeat("x", maxSkillDescriptionChars+1), 1),
		"empty body":           strings.Replace(valid, "Body.\n", "\n", 1),
		"oversized body":       strings.Replace(valid, "Body.", strings.Repeat("x", maxSkillBodyBytes), 1),
	} {
		if _, err := skillBody("lsh-x", content); err == nil {
			t.Errorf("skillBody accepted a skill with %s", name)
		}
	}
}

// Once the transitional workspace assets are deleted, the single-file sections
// are the rules followed by the skills each one names.
func TestJoinPromptSectionsCarriesEveryRuleAndSkillBodyOnce(t *testing.T) {
	renderer, err := newPromptRenderer(model.AgentClaudeCode, RoutingOptions{ReviewContract: fakeModuleContract})
	if err != nil {
		t.Fatal(err)
	}
	files, err := buildClaudeGlobalFiles(renderer)
	if err != nil {
		t.Fatal(err)
	}
	orchestrator, routing, err := joinPromptSections(files)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(orchestrator, files.rules[0].content) || !strings.HasPrefix(routing, files.rules[1].content) {
		t.Fatal("each section must open with its rule")
	}
	for _, skill := range files.skills {
		body, err := skillBody(skill.name, skill.content)
		if err != nil {
			t.Fatal(err)
		}
		block := "\n### " + skill.name + "\n\n" + body
		if got := strings.Count(orchestrator, block) + strings.Count(routing, block); got != 1 {
			t.Errorf("skill %s body appears %d times across the two sections, want 1", skill.name, got)
		}
	}
	if strings.Contains(orchestrator+routing, "\n---\nname: ") {
		t.Error("a section carries skill frontmatter")
	}

	orphan := claudeGlobalFiles{rules: files.rules, skills: append(files.skills[:len(files.skills):len(files.skills)],
		claudeGlobalFile{"lsh-unnamed", "---\nname: lsh-unnamed\ndescription: \"x\"\n---\n\nBody.\n"})}
	if _, _, err := joinPromptSections(orphan); err == nil {
		t.Error("a skill no rule names was dropped silently")
	}
}
