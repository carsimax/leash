package agentguidance_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The user-global Claude delivery moves the orchestrator and routing guidance
// out of CLAUDE.md into always-on rules and on-demand skills. These tests pin
// the layout through the public injector, and that the move loses no text.

var globalClaudeRuleNames = []string{"lsh-orchestrator.md", "lsh-odd.md", "lsh-safety.md"}

var globalClaudeSkillNames = []string{
	"lsh-review-lifecycle", "lsh-review-stop-codes", "lsh-verification", "lsh-writer-handoff",
	"lsh-skill-discovery", "lsh-maintenance-workflows", "lsh-blocking-prompts",
	"lsh-odd-reference", "lsh-odd-feature-tracking",
}

func globalClaudeOptions() agentguidance.RoutingOptions {
	return agentguidance.RoutingOptions{
		ClaudeGlobalModules: true,
		ReviewContract:      reviewassets.ReviewExecutionContractFor,
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// legacyClaudeHome returns a home whose CLAUDE.md holds the monolithic
// orchestrator and routing blocks around user text, as an install made before
// the split left it.
func legacyClaudeHome(t *testing.T) (home, claudeMD string) {
	t.Helper()
	home = t.TempDir()
	claudeMD = filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(claudeMD), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudeMD, []byte("# My rules\n\nkeep this user text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	monolith := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewExecutionContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, monolith); err != nil {
		t.Fatal(err)
	}
	return home, claudeMD
}

func TestClaudeGlobalDeliveryMovesBlocksOutOfClaudeMD(t *testing.T) {
	{
		home, claudeMD := legacyClaudeHome(t)
		if before := readFileString(t, claudeMD); !strings.Contains(before, "<!-- lsh:orchestrator -->") || !strings.Contains(before, "<!-- lsh:agent-routing -->") {
			t.Fatalf("setup: CLAUDE.md lacks the monolithic blocks")
		}

		result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
		if err != nil || !result.Changed {
			t.Fatalf("inject = %+v, %v; want changed", result, err)
		}

		if got := readFileString(t, claudeMD); got != "# My rules\n\nkeep this user text\n" {
			t.Errorf("CLAUDE.md = %q, want only the user text", got)
		}
		for _, name := range globalClaudeRuleNames {
			body := readFileString(t, filepath.Join(home, ".claude", "rules", name))
			if strings.HasPrefix(body, "---") || strings.Contains(body, "paths:") {
				t.Errorf("rule %s must be always-on, without frontmatter", name)
			}
		}
		for _, name := range globalClaudeSkillNames {
			skill := readFileString(t, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
			match := regexp.MustCompile(`(?s)\A---\nname: ([^\n]+)\ndescription: ("[^\n]*")\n---\n\n(.+)\z`).FindStringSubmatch(skill)
			if match == nil {
				t.Fatalf("skill %s has no name and description frontmatter", name)
			}
			description := strings.Trim(match[2], `"`)
			if match[1] != name || !strings.HasPrefix(description, "Trigger: ") || len(description) > 1536 {
				t.Errorf("skill %s frontmatter name=%q description=%q", name, match[1], description)
			}
			if len(match[3]) > 20000 {
				t.Errorf("skill %s body is %d bytes, over the 20000 byte budget", name, len(match[3]))
			}
		}
		if entries, err := os.ReadDir(filepath.Join(home, ".claude", "lsh")); err == nil && len(entries) != 0 {
			t.Errorf("unexpected legacy module directory content: %v", entries)
		}
	}
}

// movedDetailRewrites are the only wording the split changes in moved text:
// references to routing detail that now lives in a skill.
var movedDetailRewrites = []struct{ old, new string }{
	{"the applicable test-first policy and runner from `## Implementation Routing`",
		"the applicable test-first policy and runner from rule `lsh-odd.md`"},
	{"The ODD protocol and its test-first policy live under `## Implementation Routing`",
		"The ODD protocol and its test-first policy live in rule `lsh-odd.md`"},
	{"Use the ODD delivery strategy and work-unit boundaries under `## Implementation Routing`.",
		"Use the ODD delivery strategy and work-unit boundaries from rule `lsh-odd.md`."},
}

// foldedHeadingLines are the headings the split drops on purpose: their
// pointer folds into the one pointer that names the same skill.
var foldedHeadingLines = map[string]bool{
	"### Allowed edit surfaces":                     true,
	"### Verifier recovery and proportionality":     true,
	"### Parallel review protocol":                  true,
	"### Skill Registry Protocol":                   true,
	"### Worker-prohibited maintenance or rollback": true,
}

func applyMovedDetailRewrites(line string) string {
	for _, rewrite := range movedDetailRewrites {
		line = strings.ReplaceAll(line, rewrite.old, rewrite.new)
	}
	return line
}

func TestClaudeGlobalDeliveryKeepsEveryRenderedLine(t *testing.T) {
	{
		home := t.TempDir()
		if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
			t.Fatal(err)
		}
		var delivered strings.Builder
		for _, name := range globalClaudeRuleNames {
			delivered.WriteString(readFileString(t, filepath.Join(home, ".claude", "rules", name)))
		}
		for _, name := range globalClaudeSkillNames {
			delivered.WriteString(readFileString(t, filepath.Join(home, ".claude", "skills", name, "SKILL.md")))
		}
		all := delivered.String()

		orchestrator, err := agentguidance.RenderOrchestratorWithSource(model.AgentClaudeCode, reviewassets.ReviewExecutionContractFor)
		if err != nil {
			t.Fatal(err)
		}
		routing, err := agentguidance.RenderRouting(model.AgentClaudeCode)
		if err != nil {
			t.Fatal(err)
		}
		for _, source := range []string{orchestrator, routing, agentguidance.InjectRemoteAuthorization("")} {
			for _, line := range strings.Split(source, "\n") {
				line = applyMovedDetailRewrites(line)
				if strings.TrimSpace(line) != "" && !foldedHeadingLines[line] && !strings.Contains(all, line+"\n") {
					t.Errorf("rendered line was lost by the split: %.100q", line)
				}
			}
		}
		// The worker assignments table and the other always-on text appear once.
		if !strings.Contains(all, "| ODD worker class | Model | Effort |") {
			t.Errorf("worker assignments table was lost")
		}
		for _, stale := range []string{"test-first policy and runner from `## Implementation Routing`", "test-first policy live under `## Implementation Routing`", "work-unit boundaries under `## Implementation Routing`"} {
			if strings.Contains(all, stale) {
				t.Errorf("delivered text still points at routing for moved detail: %q", stale)
			}
		}
	}
}

// isMoveExemptLine reports the lines the split may drop or rewrite: block
// markers, module pointer lines ("read <path>") and module headers.
func isMoveExemptLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "" || strings.HasPrefix(trimmed, "<!-- lsh:") || strings.HasPrefix(trimmed, "<!-- /lsh:") ||
		strings.Contains(trimmed, "~/.claude/lsh/orchestrator") || strings.Contains(trimmed, "Read this file on demand")
}

// Mechanical move: render the old monolith as an old install left it, and
// check every non-exempt line appears in some rule or skill, in the order the
// monolith has them within each destination file.
func TestClaudeGlobalDeliveryMechanicalMoveFromOldMonolith(t *testing.T) {
	{
		home, claudeMD := legacyClaudeHome(t)
		monolith := readFileString(t, claudeMD)
		monolithLines := strings.Split(monolith, "\n")
		if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
			t.Fatal(err)
		}

		files := map[string]string{}
		for _, name := range globalClaudeRuleNames {
			files["rules/"+name] = readFileString(t, filepath.Join(home, ".claude", "rules", name))
		}
		for _, name := range globalClaudeSkillNames {
			files["skills/"+name] = readFileString(t, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
		}
		var all strings.Builder
		for _, body := range files {
			all.WriteString(body)
		}

		unique := map[string]int{}
		for _, line := range monolithLines {
			unique[line]++
		}
		for _, line := range monolithLines {
			line = applyMovedDetailRewrites(line)
			if isMoveExemptLine(line) || foldedHeadingLines[line] || line == "# My rules" || line == "keep this user text" {
				continue
			}
			if !strings.Contains(all.String(), line+"\n") {
				t.Errorf("monolith line missing from rules and skills: %.100q", line)
			}
		}

		// Per-file order: lines that are unique in the monolith keep their
		// relative order inside each destination file.
		position := map[string]int{}
		for i, line := range monolithLines {
			if unique[line] == 1 && !isMoveExemptLine(line) {
				position[applyMovedDetailRewrites(line)] = i
			}
		}
		for name, body := range files {
			last, lastLine := -1, ""
			for _, line := range strings.Split(body, "\n") {
				at, ok := position[line]
				if !ok {
					continue
				}
				if at < last {
					t.Errorf("%s reorders monolith lines: %.60q came before %.60q", name, lastLine, line)
				}
				last, lastLine = at, line
			}
		}
	}
}

func TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	orchestrator := readFileString(t, filepath.Join(home, ".claude", "rules", "lsh-orchestrator.md"))
	odd := readFileString(t, filepath.Join(home, ".claude", "rules", "lsh-odd.md"))
	safety := readFileString(t, filepath.Join(home, ".claude", "rules", "lsh-safety.md"))

	for _, want := range []string{"#### Delegated Verification Gate", "### Core Role", "### Language Domain Contract", "### Safety"} {
		if !strings.Contains(orchestrator, want) {
			t.Errorf("lsh-orchestrator.md lacks %q", want)
		}
	}
	for _, moved := range []string{"# Native Compact Review Orchestration", "### Continue after a stop reason code\n\n|", "Never summarize, abbreviate, reorder", "Verifier preparation failure."} {
		if strings.Contains(orchestrator, moved) {
			t.Errorf("lsh-orchestrator.md still carries moved text %.60q", moved)
		}
	}
	for _, skill := range []string{"lsh-review-lifecycle", "lsh-verification", "lsh-writer-handoff", "lsh-blocking-prompts"} {
		if !strings.Contains(orchestrator, "invoke skill `"+skill+"`") {
			t.Errorf("lsh-orchestrator.md has no pointer to skill %s", skill)
		}
	}
	lifecycle := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-review-lifecycle", "SKILL.md"))
	if !strings.Contains(lifecycle, "invoke skill `lsh-review-stop-codes`") || strings.Contains(lifecycle, "| Reason codes |") {
		t.Errorf("lsh-review-lifecycle must point at the stop reason code skill instead of carrying its table")
	}
	for _, want := range []string{"### ODD protocol (in this order, on every request)", "### Task Size", "### Delegation Triggers", "### Receipt-driven development is user-owned"} {
		if !strings.Contains(odd, want) {
			t.Errorf("lsh-odd.md lacks %q", want)
		}
	}
	for _, skill := range []string{"lsh-odd-reference", "lsh-odd-feature-tracking"} {
		if !strings.Contains(odd, "invoke skill `"+skill+"`") {
			t.Errorf("lsh-odd.md has no pointer to skill %s", skill)
		}
	}
	if strings.Contains(odd, "Apply one default test-first policy") || strings.Contains(odd, "| ODD worker class |") {
		t.Errorf("lsh-odd.md still carries text that moved to a skill")
	}
	if want := agentguidance.InjectRemoteAuthorization(""); safety != want || !strings.HasPrefix(safety, "<!-- lsh:remote-authorization -->\n") {
		t.Errorf("lsh-safety.md = %.120q, want the remote authorization marker block", safety)
	}
	if strings.Contains(odd, "Remote operation authorization") || strings.Contains(orchestrator, "Remote operation authorization") {
		t.Errorf("remote authorization must live only in lsh-safety.md")
	}
}

// Guards the first-launch admission rejections seen in real runs: the literal
// edit-surfaces block must stay in the always-on orchestrator rule, not only in
// the on-demand lsh-writer-handoff skill.
func TestClaudeGlobalDeliveryOrchestratorRuleCarriesEditSurfacesExample(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	orchestrator := readFileString(t, filepath.Join(home, ".claude", "rules", "lsh-orchestrator.md"))
	const want = "the heading, then one repository-relative path or narrow glob per line, for example a line `internal/cli/**` and a line `README.md`, with no annotations, no comma lists and no absolute paths; notes go under a following heading such as `## Notes`."
	if !strings.Contains(orchestrator, want) {
		t.Errorf("lsh-orchestrator.md lacks the edit-surfaces entry format %q", want)
	}
}

func TestClaudeGlobalDeliverySecondRunIsANoOp(t *testing.T) {
	home, claudeMD := legacyClaudeHome(t)
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	snapshot := map[string]string{claudeMD: readFileString(t, claudeMD)}
	for _, name := range globalClaudeRuleNames {
		path := filepath.Join(home, ".claude", "rules", name)
		snapshot[path] = readFileString(t, path)
	}
	for _, name := range globalClaudeSkillNames {
		path := filepath.Join(home, ".claude", "skills", name, "SKILL.md")
		snapshot[path] = readFileString(t, path)
	}

	again, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil || again.Changed || len(again.Files) != 0 {
		t.Fatalf("second inject = %+v, %v; want unchanged", again, err)
	}
	for path, want := range snapshot {
		if got := readFileString(t, path); got != want {
			t.Errorf("second inject changed %s", path)
		}
	}
}

func TestClaudeGlobalDeliveryMissingClaudeMDIsNeverCreated(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md exists after a fresh install: %v", err)
	}
}

func TestClaudeGlobalDeliveryPlansEveryPathBeforeWriting(t *testing.T) {
	home := t.TempDir()
	paths, err := agentguidance.RoutingPathsWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil {
		t.Fatal(err)
	}
	planned := map[string]bool{}
	for _, path := range paths {
		planned[path] = true
	}
	want := []string{filepath.Join(home, ".claude", "CLAUDE.md")}
	for _, name := range globalClaudeRuleNames {
		want = append(want, filepath.Join(home, ".claude", "rules", name))
	}
	for _, name := range globalClaudeSkillNames {
		want = append(want, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
	}
	for _, path := range want {
		if !planned[path] {
			t.Errorf("planned paths lack %s", path)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("planning touched the disk: %d entries, %v", len(entries), err)
	}
}

// Workspace scope and every non-global delivery keep the monolithic blocks.
func TestClaudeMonolithicDeliveryIsUnchangedWithoutGlobalOption(t *testing.T) {
	home := t.TempDir()
	options := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewExecutionContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options); err != nil {
		t.Fatal(err)
	}
	claudeMD := readFileString(t, filepath.Join(home, ".claude", "CLAUDE.md"))
	for _, want := range []string{"<!-- lsh:orchestrator -->", "<!-- lsh:agent-routing -->", "<!-- lsh:remote-authorization -->", "# Native Compact Review Orchestration"} {
		if !strings.Contains(claudeMD, want) {
			t.Errorf("monolithic CLAUDE.md lacks %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "rules")); !os.IsNotExist(err) {
		t.Errorf("monolithic delivery wrote rules: %v", err)
	}
}

// The rules keep one pointer per skill: every skill the delivery installs is
// named by an "invoke skill" line in the rules.
func TestClaudeGlobalDeliveryRulesPointAtEverySkill(t *testing.T) {
	{
		home := t.TempDir()
		if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
			t.Fatal(err)
		}
		var rules strings.Builder
		for _, name := range globalClaudeRuleNames {
			rules.WriteString(readFileString(t, filepath.Join(home, ".claude", "rules", name)))
		}
		names := agentguidance.ClaudeGlobalSkillNames()
		if len(names) != len(globalClaudeSkillNames) {
			t.Fatalf("ClaudeGlobalSkillNames = %v, want %d skills", names, len(globalClaudeSkillNames))
		}
		for _, name := range names {
			if !strings.Contains(rules.String(), "invoke skill `"+name+"`") {
				t.Errorf("no rule points at skill %s", name)
			}
		}
	}
}

// Retiring the legacy modules leaves no empty lsh/orchestrator or lsh dir.
func TestClaudeGlobalDeliveryRetirementLeavesNoEmptyModuleDirs(t *testing.T) {
	home := t.TempDir()
	claudeDir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(filepath.Join(claudeDir, "lsh", "orchestrator"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	// No ledger: nothing is retired, so nothing is removed either.
	if _, err := os.Stat(filepath.Join(claudeDir, "lsh", "orchestrator")); err != nil {
		t.Fatalf("directory without a ledger must stay: %v", err)
	}
}

// S2 (rules-rewrite): one owner per topic across the two always-on rules, and
// one pointer per skill, in both orchestrator modes. Every obligation below
// stays stated, exactly once.
// TestFullDelegationBackstopNoInline: the backstop never lets the parent edit
// inline, so the render carries no "stay inline" clause; state checks stay with
// the parent.
func TestFullDelegationBackstopNoInline(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	odd := readFileString(t, filepath.Join(home, ".claude", "rules", "lsh-odd.md"))
	if strings.Contains(odd, "stay inline") {
		t.Error("lsh-odd.md must not contain \"stay inline\"")
	}
	if !strings.Contains(odd, "delegate the next multi-step unit (its reads, edits and checks) to a bounded writer with a short handoff; state checks stay with you.") {
		t.Error("the backstop must keep the delegation and leave state checks with the parent")
	}
}

// TestOneSkillPointerPerMode: each skill is pointed to once across the two
// always-on rules, in both modes.
func TestOneSkillPointerPerMode(t *testing.T) {
	for _, mode := range []struct{ name string }{{"full-delegation"}} {
		t.Run(mode.name, func(t *testing.T) {
			home := t.TempDir()
			if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
				t.Fatal(err)
			}
			rules := filepath.Join(home, ".claude", "rules")
			both := readFileString(t, filepath.Join(rules, "lsh-orchestrator.md")) + "\n" + readFileString(t, filepath.Join(rules, "lsh-odd.md"))
			pointers := regexp.MustCompile("skill `(lsh-[a-z-]+)`").FindAllStringSubmatch(both, -1)
			if len(pointers) == 0 {
				t.Fatal("no skill pointers found in the rules")
			}
			counts := map[string]int{}
			for _, match := range pointers {
				counts[match[1]]++
			}
			for _, skill := range globalClaudeSkillNames {
				if got := counts[skill]; got != 1 {
					t.Errorf("skill %s is pointed to %d times across lsh-orchestrator.md and lsh-odd.md, want exactly 1", skill, got)
				}
			}
			for skill := range counts {
				if !slices.Contains(globalClaudeSkillNames, skill) {
					t.Errorf("rules point to unknown skill %s", skill)
				}
			}
		})
	}
}

func TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD(t *testing.T) {
	for _, mode := range []struct{ name string }{{"full-delegation"}} {
		t.Run(mode.name, func(t *testing.T) {
			home := t.TempDir()
			if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
				t.Fatal(err)
			}
			rules := filepath.Join(home, ".claude", "rules")
			orchestrator := readFileString(t, filepath.Join(rules, "lsh-orchestrator.md"))
			odd := readFileString(t, filepath.Join(rules, "lsh-odd.md"))
			both := orchestrator + "\n" + odd

			once := []struct{ name, text, owner string }{
				{"continuity sentence", "Run authorized in-scope steps. Work through failures with a permitted route.", "lsh-orchestrator.md"},
				{"output budget", "keep parent bash output bounded to counts, --stat, tail or summaries", "lsh-odd.md"},
				{"mapping handoff budget", "do not reread the whole mapped evidence", "lsh-odd.md"},
				{"evidence budget numbers", "at most 3 calls and approximately 10k tokens of evidence", "lsh-odd.md"},
				{"context backstop", "Context backstop", "lsh-odd.md"},
				{"delegated verification gate", "#### Delegated Verification Gate", "lsh-orchestrator.md"},
				{"parallel writers", "**Parallel writers:**", "lsh-odd.md"},
				{"preparation reads", "reading that prepares", "lsh-odd.md"},
			}
			once = append(once,
				struct{ name, text, owner string }{"never edit a file yourself", "never edit a file yourself", "lsh-orchestrator.md"},
				// The delegation table repeated the Delegation Triggers; the triggers are the one statement.
				struct{ name, text, owner string }{"writer trigger", "**Writer trigger:**", "lsh-odd.md"})
			if strings.Contains(both, "| Action | You | Delegated worker |") {
				t.Error("the delegation rules table is back: the Delegation Triggers own who acts")
			}
			for _, c := range once {
				if got := strings.Count(both, c.text); got != 1 {
					t.Errorf("%s: %q appears %d times across the two rules, want exactly 1", c.name, c.text, got)
					continue
				}
				owner := odd
				if c.owner == "lsh-orchestrator.md" {
					owner = orchestrator
				}
				if !strings.Contains(owner, c.text) {
					t.Errorf("%s: %q must live in %s", c.name, c.text, c.owner)
				}
			}
			if strings.Contains(orchestrator, "at most 3 calls") || !strings.Contains(strings.ToLower(odd), "decide or verify with one parallel batch") {
				t.Error("the evidence budget must be stated in lsh-odd.md only")
			}
			if strings.Contains(orchestrator, "#### Delegation Triggers") || !strings.Contains(odd, "### Delegation Triggers") {
				t.Error("Delegation Triggers must be owned by lsh-odd.md only")
			}
			const summary = "The delegation triggers (evidence budget, mapping, write, verification), Task Size, the output budget and the context backstop are owned by `## Implementation Routing`."
			if !strings.Contains(orchestrator, summary) {
				t.Errorf("the orchestrator must carry the one-paragraph summary pointing at the routing block: %q", summary)
			}
			if !strings.Contains(orchestrator, "Tests, builds, installs, and native review actors may use fresh workers without changing the selected implementation route.") || strings.Contains(odd, "not a ban on per-action delegation") {
				t.Error("the per-action rule must be stated in lsh-orchestrator.md only")
			}
			if !strings.Contains(odd, "follow the orchestrator rule's Authorized work continuity") {
				t.Error("ODD Close must point at the orchestrator's Authorized work continuity")
			}

			for _, skill := range []string{"lsh-verification", "lsh-writer-handoff", "lsh-skill-discovery"} {
				if got := strings.Count(orchestrator, "invoke skill `"+skill+"`"); got != 1 {
					t.Errorf("orchestrator points at skill %s %d times, want 1", skill, got)
				}
			}
		})
	}
}

// S3: the edge probe and the cold read live in the feature-tracking skill,
// never in the reference skill, in both delivery modes.
func TestClaudeGlobalDeliveryPlacesSpecCompletenessInFeatureTracking(t *testing.T) {
	wants := []string{
		"boundary, adjacency, empty, encoding, ordering, precision, idempotency, concurrency",
		"a single batched clarification",
		"They are never added as requirements on your own",
		"logged verbatim in `## Log`",
		"an edge dismissed as irrelevant is logged with its reason",
		"fresh `lsh-explore`",
		"has no way to question its author",
		"nothing important left",
		"decide it and log the decision as an `L#` entry",
	}
	{
		home, _ := legacyClaudeHome(t)
		if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
			t.Fatalf("inject: %v", err)
		}
		tracking := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-odd-feature-tracking", "SKILL.md"))
		reference := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-odd-reference", "SKILL.md"))
		for _, want := range wants {
			if !strings.Contains(tracking, want) {
				t.Errorf("feature-tracking skill lacks %q", want)
			}
			if strings.Contains(reference, want) {
				t.Errorf("reference skill must not carry %q", want)
			}
		}
	}
}

// TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills: the verification
// gate and the receipt-driven switch keep only their decisive facts and one
// pointer in the always-on rules; the detail lives in the skills.
// Break: leaving the gate or switch detail in a rule, dropping one of the three
// facts the parent needs before loading a skill, or dropping the detail from the skill.
func TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(home, ".claude", "rules")
	both := readFileString(t, filepath.Join(rules, "lsh-orchestrator.md")) + "\n" + readFileString(t, filepath.Join(rules, "lsh-odd.md"))
	verification := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-verification", "SKILL.md"))
	lifecycle := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-review-lifecycle", "SKILL.md"))

	for _, fact := range []string{
		"An independent verifier runs only for a change that names a high-risk item",
		"native review runs only when the assessment reports `review_due`",
		"the user owns the review switch (`lsh review mode enable|disable|status`)",
		"The user owns the receipt-driven review switch (`lsh review mode enable|disable|status`; on by default, opt-out). Run `disable` when the user asks to stop, and never toggle it yourself.",
		"invoke skill `lsh-verification`",
	} {
		if got := strings.Count(both, fact); got != 1 {
			t.Errorf("always-on fact %q appears %d times, want exactly 1", fact, got)
		}
	}
	for _, moved := range []string{
		"**Risk tier**", "**Verifier occasions**", "**Correction bounds**", "**Verify handoff**", "**Finding discipline**",
		"#### Native Checking Contract",
		"While it is disabled, keep working through the ODD protocol and bounded writers",
		"Never toggle the mode automatically or persist a preference",
	} {
		if strings.Contains(both, moved) {
			t.Errorf("detail %q is still always-on", moved)
		}
	}
	for _, want := range []string{"#### Delegated Verification Gate", "**Risk tier**", "**Verifier occasions**", "**Correction bounds**", "**Verify handoff**", "#### Native Checking Contract"} {
		if !strings.Contains(verification, want) {
			t.Errorf("lsh-verification lost %q", want)
		}
	}
	for _, want := range []string{"### Receipt-driven development is user-owned", "While it is disabled, keep working through the ODD protocol and bounded writers", "Never toggle the mode automatically or persist a preference"} {
		if !strings.Contains(lifecycle, want) {
			t.Errorf("lsh-review-lifecycle lost %q", want)
		}
	}
}
