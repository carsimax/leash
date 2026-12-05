package agentguidance_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The behavior checklist names every numbered behavior of the prompt specs and
// the installed file that states it, without quoting the sentence. A behavior
// is located by an anchor comment in the authored text, `<!-- b:<id> -->`, which
// the render strips. Ids:
//
//	R<n>  docs/specs/prompts/go-embedded/lsh-odd-rules.md, section 2 (R38.<trigger> is a row of its trigger table)
//	G<n>  docs/specs/prompts/go-embedded/generated-skills.md, section 2
//	O<n>  docs/specs/prompts/core/orchestrator.md, section 2
//	S<n>  docs/specs/prompts/core/lsh-orchestrator-sections.md, section 2
//
// A row with a file is always loaded when the file is a rule and on demand when
// it is a skill. A row with a check instead of a file is a property of the
// delivery that no sentence states; the named test covers it. A behavior the
// prompt no longer states is in droppedBehaviors instead of the table. The
// owning file of each row follows docs/specs/prompts/orchestrator-allocation.md.
type behavior struct {
	id    string
	file  string // owning installed file, relative to ~/.claude
	check string // test that covers a behavior no sentence states
}

func (b behavior) alwaysLoaded() bool { return strings.HasPrefix(b.file, "rules/") }

var behaviorChecklist = []behavior{
	{id: "R1", file: "rules/lsh-odd.md"},
	{id: "R2", file: "rules/lsh-odd.md"},
	{id: "R3", file: "rules/lsh-odd.md"},
	{id: "R4", file: "rules/lsh-odd.md"},
	{id: "R5", file: "rules/lsh-odd.md"},
	{id: "R6", file: "rules/lsh-odd.md"},
	{id: "R7", file: "rules/lsh-odd.md"},
	{id: "R8", file: "rules/lsh-odd.md"},
	{id: "R9", file: "rules/lsh-odd.md"},
	{id: "R10", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "R11", file: "rules/lsh-odd.md"},
	{id: "R12", file: "rules/lsh-orchestrator.md"},
	{id: "R13", file: "skills/lsh-verification/SKILL.md"},
	{id: "R14", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "R15", file: "rules/lsh-odd.md"},
	{id: "R16", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "R17", file: "rules/lsh-odd.md"},
	{id: "R18", file: "rules/lsh-odd.md"},
	{id: "R19", file: "rules/lsh-odd.md"},
	{id: "R20", file: "skills/lsh-verification/SKILL.md"},
	{id: "R21", file: "rules/lsh-odd.md"},
	{id: "R22", file: "rules/lsh-odd.md"},
	{id: "R23", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "R24", file: "rules/lsh-odd.md"},
	{id: "R25", file: "rules/lsh-odd.md"},
	{id: "R26", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "R27", file: "rules/lsh-odd.md"},
	{id: "R28", file: "rules/lsh-odd.md"},
	{id: "R29", file: "rules/lsh-odd.md"},
	{id: "R30", file: "rules/lsh-odd.md"},
	{id: "R31", file: "rules/lsh-odd.md"},
	{id: "R32", file: "rules/lsh-odd.md"},
	{id: "R33", file: "skills/lsh-verification/SKILL.md"},
	{id: "R34", file: "rules/lsh-odd.md"},
	{id: "R35", file: "rules/lsh-orchestrator.md"},
	{id: "R36", file: "rules/lsh-odd.md"},
	{id: "R38", file: "rules/lsh-orchestrator.md"},
	{id: "R39", check: "TestEveryGeneratedSkillIsIndexedExactlyOnce"},
	{id: "R40", file: "rules/lsh-orchestrator.md"},
	{id: "R41", check: "TestEveryGeneratedSkillIsIndexedExactlyOnce"},
	{id: "R38.ask", file: "rules/lsh-odd.md"},
	{id: "R38.invariants", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "R38.mapping", file: "rules/lsh-orchestrator.md"},
	{id: "R38.output", file: "rules/lsh-odd.md"},
	{id: "R38.parallel", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "R38.preparation", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "R38.route", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "R38.tracking", file: "rules/lsh-odd.md"},
	{id: "R38.verification", file: "rules/lsh-orchestrator.md"},
	{id: "R38.writer", file: "rules/lsh-orchestrator.md"},
	{id: "G1", check: "TestInstalledFileSetAndFrontmatterShape"},
	{id: "G2", check: "TestEveryGeneratedSkillIsIndexedExactlyOnce"},
	{id: "G3", check: "TestEveryGeneratedSkillIsIndexedExactlyOnce"},
	{id: "G4", check: "TestWorkspacePromptCarriesEveryBody"},
	{id: "G5", check: "TestInstalledFileSetAndFrontmatterShape"},
	{id: "G6", file: "rules/lsh-orchestrator.md"},
	{id: "G7", file: "rules/lsh-orchestrator.md"},
	{id: "G8", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G9", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G10", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G11", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G12", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G13", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G14", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G15", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G16", file: "skills/lsh-odd-reference/SKILL.md"},
	{id: "G18", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G19", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G20", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G21", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G22", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G23", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G24", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G25", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G26", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G27", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G28", file: "skills/lsh-odd-feature-tracking/SKILL.md"},
	{id: "G29", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G30", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G31", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G32", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G33", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G34", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G35", file: "skills/lsh-review-lifecycle/SKILL.md"},
	{id: "G36", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "G37", check: "TestWriterHandoffCarriesTheAssignmentsTable"},
	{id: "O1", file: "rules/lsh-orchestrator.md"},
	{id: "O2", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O3", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O4", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O5", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O6", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O7", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O8", file: "skills/lsh-blocking-prompts/SKILL.md"},
	{id: "O9", file: "rules/lsh-orchestrator.md"},
	{id: "O10", file: "rules/lsh-orchestrator.md"},
	{id: "O11", file: "rules/lsh-orchestrator.md"},
	{id: "O12", file: "rules/lsh-orchestrator.md"},
	{id: "O13", file: "rules/lsh-orchestrator.md"},
	{id: "O14", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "O15", file: "rules/lsh-orchestrator.md"},
	{id: "O16", file: "skills/lsh-verification/SKILL.md"},
	{id: "O17", file: "skills/lsh-verification/SKILL.md"},
	{id: "O18", file: "skills/lsh-verification/SKILL.md"},
	{id: "O19", file: "skills/lsh-verification/SKILL.md"},
	{id: "O20", file: "skills/lsh-verification/SKILL.md"},
	{id: "O21", file: "skills/lsh-verification/SKILL.md"},
	{id: "O22", file: "skills/lsh-verification/SKILL.md"},
	{id: "O23", file: "skills/lsh-verification/SKILL.md"},
	{id: "O24", check: "TestReviewSkillsCarryTheReviewContract"},
	{id: "S2", file: "rules/lsh-orchestrator.md"},
	{id: "S3", file: "rules/lsh-orchestrator.md"},
	{id: "S4", file: "rules/lsh-orchestrator.md"},
	{id: "S5", file: "rules/lsh-orchestrator.md"},
	{id: "S6", file: "rules/lsh-orchestrator.md"},
	{id: "S7", file: "rules/lsh-orchestrator.md"},
	{id: "S8", file: "rules/lsh-orchestrator.md"},
	{id: "S9", file: "rules/lsh-orchestrator.md"},
	{id: "S10", file: "rules/lsh-odd.md"},
	{id: "S11", file: "rules/lsh-odd.md"},
	{id: "S12", file: "rules/lsh-odd.md"},
	{id: "S13", file: "rules/lsh-orchestrator.md"},
	{id: "S14", file: "rules/lsh-orchestrator.md"},
	{id: "S15", file: "rules/lsh-orchestrator.md"},
	{id: "S16", file: "rules/lsh-orchestrator.md"},
	{id: "S17", file: "rules/lsh-orchestrator.md"},
	{id: "S18", file: "rules/lsh-orchestrator.md"},
	{id: "S19", file: "rules/lsh-orchestrator.md"},
	{id: "S20", file: "rules/lsh-orchestrator.md"},
	{id: "S22", file: "rules/lsh-orchestrator.md"},
	{id: "S23", file: "rules/lsh-orchestrator.md"},
	{id: "S24", file: "rules/lsh-orchestrator.md"},
	{id: "S25", file: "rules/lsh-orchestrator.md"},
	{id: "S26", file: "rules/lsh-orchestrator.md"},
	{id: "S27", file: "rules/lsh-orchestrator.md"},
	{id: "S28", check: "TestLanguageContractNamesNoSpecificLanguage"},
	{id: "S29", file: "skills/lsh-verification/SKILL.md"},
	{id: "S30", file: "skills/lsh-verification/SKILL.md"},
	{id: "S31", file: "rules/lsh-orchestrator.md"},
	{id: "S32", file: "skills/lsh-verification/SKILL.md"},
	{id: "S33", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S34", file: "skills/lsh-verification/SKILL.md"},
	{id: "S35", file: "rules/lsh-orchestrator.md"},
	{id: "S36", file: "skills/lsh-verification/SKILL.md"},
	{id: "S37", file: "skills/lsh-verification/SKILL.md"},
	{id: "S38", file: "skills/lsh-verification/SKILL.md"},
	{id: "S39", file: "skills/lsh-verification/SKILL.md"},
	{id: "S40", file: "rules/lsh-orchestrator.md"},
	{id: "S41", file: "rules/lsh-orchestrator.md"},
	{id: "S42", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S43", file: "rules/lsh-orchestrator.md"},
	{id: "S44", file: "rules/lsh-orchestrator.md"},
	{id: "S45", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S46", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S47", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S48", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S49", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S50", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S51", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S52", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S53", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S54", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S55", file: "skills/lsh-writer-handoff/SKILL.md"},
	{id: "S56", file: "skills/lsh-verification/SKILL.md"},
	{id: "S57", file: "skills/lsh-verification/SKILL.md"},
	{id: "S58", file: "skills/lsh-verification/SKILL.md"},
	{id: "S59", file: "skills/lsh-verification/SKILL.md"},
	{id: "S60", file: "skills/lsh-verification/SKILL.md"},
	{id: "S61", file: "skills/lsh-verification/SKILL.md"},
	{id: "S62", file: "skills/lsh-verification/SKILL.md"},
	{id: "S63", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S64", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S65", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S66", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S67", file: "skills/lsh-maintenance-workflows/SKILL.md"},
	{id: "S68", file: "skills/lsh-skill-discovery/SKILL.md"},
	{id: "S69", file: "skills/lsh-skill-discovery/SKILL.md"},
	{id: "S70", file: "skills/lsh-skill-discovery/SKILL.md"},
	{id: "S71", file: "skills/lsh-skill-discovery/SKILL.md"},
	{id: "S72", file: "skills/lsh-skill-discovery/SKILL.md"},
	{id: "S73", file: "skills/lsh-skill-discovery/SKILL.md"},
}

// droppedBehaviors are spec behaviors the rewritten prompt states nowhere, each
// with the reason: a dead variant, a duplicate of another behavior, or a rule
// that code enforces and announces. The allocation and the owner sign-off are
// in docs/specs/prompts/orchestrator-allocation.md.
var droppedBehaviors = map[string]string{
	"R37":          "duplicate of R8 and R38.writer: that size never decides who writes is stated once in each",
	"R38.backstop": "announced by code: internal/oddsignal/backstop.go emits the Context backstop notice with the action to take",
	"G17":          "duplicate of R8, R9 and R30: when tracking starts is owned by lsh-odd.md",
	"O25":          "duplicate of O18 (the engine owns the checking plan) and S43 (delivery is the user's)",
	"S1":           "plan section 1 drops the identity line: persona and output style are installed by their own component and apply without it; S23 keeps the boundary",
	"S21":          "plan section 1 drops the mental model: duplicate of R1, R29 and R30",
}

// behaviorCounts is the number of behaviors each spec numbers.
var behaviorCounts = map[string]int{"R": 41 + 11, "G": 37, "O": 25, "S": 73}

var behaviorAnchorPattern = regexp.MustCompile(`<!-- b:([A-Za-z0-9.]+) -->`)

func TestBehaviorChecklistLocatesEveryBehaviorInOneFile(t *testing.T) {
	authored, err := agentguidance.AuthoredClaudeGlobalFiles(installedGlobalOptions())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{} // id -> files carrying its anchor, one entry per occurrence
	for _, path := range sortedKeys(authored) {
		for _, match := range behaviorAnchorPattern.FindAllStringSubmatch(authored[path], -1) {
			found[match[1]] = append(found[match[1]], path)
		}
	}

	listed := map[string]bool{}
	for _, row := range behaviorChecklist {
		if listed[row.id] {
			t.Errorf("behavior %s is listed twice", row.id)
		}
		listed[row.id] = true
		switch {
		case row.file == "" && row.check == "":
			t.Errorf("behavior %s has neither an owning file nor a covering test", row.id)
		case row.file == "":
			if coveringTests[row.check] == nil {
				t.Errorf("behavior %s names covering test %s, which is not registered in coveringTests", row.id, row.check)
			}
			if len(found[row.id]) != 0 {
				t.Errorf("behavior %s is covered by a test but is also anchored in %v", row.id, found[row.id])
			}
		default:
			if _, ok := authored[row.file]; !ok {
				t.Errorf("behavior %s names %s, which is not an installed file", row.id, row.file)
			}
			if got := found[row.id]; len(got) != 1 || got[0] != row.file {
				t.Errorf("behavior %s must be anchored exactly once, in %s; found in %v", row.id, row.file, got)
			}
		}
	}
	for id, files := range found {
		if !listed[id] {
			t.Errorf("anchor b:%s in %v has no checklist row", id, files)
		}
	}
	for id, files := range found {
		if _, dropped := droppedBehaviors[id]; dropped {
			t.Errorf("anchor b:%s in %v marks a dropped behavior", id, files)
		}
	}
}

// specBehaviorIDs lists every behavior id the four specs number.
func specBehaviorIDs() []string {
	var ids []string
	for i := 1; i <= 41; i++ {
		ids = append(ids, "R"+strconv.Itoa(i))
	}
	for _, trigger := range []string{"ask", "backstop", "invariants", "mapping", "output", "parallel", "preparation", "route", "tracking", "verification", "writer"} {
		ids = append(ids, "R38."+trigger)
	}
	for spec, count := range map[string]int{"G": 37, "O": 25, "S": 73} {
		for i := 1; i <= count; i++ {
			ids = append(ids, spec+strconv.Itoa(i))
		}
	}
	return ids
}

// Every spec behavior is either allocated to a file or a covering test, or
// dropped with a reason, and never both.
func TestChecklistAndDroppedBehaviorsPartitionTheSpecs(t *testing.T) {
	spec := map[string]bool{}
	perSpec := map[string]int{}
	for _, id := range specBehaviorIDs() {
		spec[id] = true
		perSpec[id[:1]]++
	}
	for letter, want := range behaviorCounts {
		if perSpec[letter] != want {
			t.Fatalf("specBehaviorIDs lists %d %s behaviors, behaviorCounts says %d", perSpec[letter], letter, want)
		}
	}
	listed := map[string]bool{}
	for _, row := range behaviorChecklist {
		listed[row.id] = true
		if !spec[row.id] {
			t.Errorf("checklist row %s is no spec behavior", row.id)
		}
		if _, dropped := droppedBehaviors[row.id]; dropped {
			t.Errorf("behavior %s is both in the checklist and dropped", row.id)
		}
	}
	for id, reason := range droppedBehaviors {
		if !spec[id] {
			t.Errorf("dropped behavior %s is no spec behavior", id)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("dropped behavior %s has no justification", id)
		}
	}
	for id := range spec {
		if _, dropped := droppedBehaviors[id]; !listed[id] && !dropped {
			t.Errorf("spec behavior %s is neither in the checklist nor dropped", id)
		}
	}
}

// Stripping the anchors is the only difference between the authored and the
// installed text.
func TestAuthoredFilesAreTheInstalledFilesPlusAnchors(t *testing.T) {
	authored, err := agentguidance.AuthoredClaudeGlobalFiles(installedGlobalOptions())
	if err != nil {
		t.Fatal(err)
	}
	_, installed := installGlobalClaude(t)
	if len(authored) != len(installed) {
		t.Fatalf("authored %d files, installed %d", len(authored), len(installed))
	}
	for path, content := range authored {
		if behaviorAnchorPattern.ReplaceAllString(content, "") != installed[path] {
			t.Errorf("%s: the authored text without its anchors is not the installed text", path)
		}
	}
}

// coveringTests are the tests a checklist row may name. Each is referenced
// here so a renamed or deleted test breaks the build instead of the row.
var coveringTests = map[string]func(*testing.T){
	"TestInstalledFileSetAndFrontmatterShape":     TestInstalledFileSetAndFrontmatterShape,
	"TestEveryGeneratedSkillIsIndexedExactlyOnce": TestEveryGeneratedSkillIsIndexedExactlyOnce,
	"TestWorkspacePromptCarriesEveryBody":         TestWorkspacePromptCarriesEveryBody,
	"TestWriterHandoffCarriesTheAssignmentsTable": TestWriterHandoffCarriesTheAssignmentsTable,
	"TestLanguageContractNamesNoSpecificLanguage": TestLanguageContractNamesNoSpecificLanguage,
	"TestReviewSkillsCarryTheReviewContract":      TestReviewSkillsCarryTheReviewContract,
}

func TestWriterHandoffCarriesTheAssignmentsTable(t *testing.T) {
	options := installedGlobalOptions()
	options.ClaudePhaseAssignments = map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: model.ClaudeModelSonnet, Effort: "low"}}
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options); err != nil {
		t.Fatal(err)
	}
	table := model.RenderClaudeODDAssignments(nil, options.ClaudePhaseAssignments)
	for _, name := range installedSkillNames {
		has := strings.Contains(mustReadFile(t, home+"/.claude/"+skillPath(name)), table)
		if want := name == "lsh-writer-handoff"; has != want {
			t.Errorf("skill %s carries the resolved assignments table = %v, want %v", name, has, want)
		}
	}
}

// The language contract is language-agnostic: it names the default artifact
// language and no other.
func TestLanguageContractNamesNoSpecificLanguage(t *testing.T) {
	_, files := installGlobalClaude(t)
	named := regexp.MustCompile(`(?i)\b(spanish|español|castellano|rioplatense|voseo|portuguese|french|german)\b`)
	for _, name := range []string{"lsh-orchestrator.md", "lsh-odd.md"} {
		if match := named.FindString(files[rulePath(name)]); match != "" {
			t.Errorf("rule %s names a specific language: %q", name, match)
		}
	}
}

// The review contract is rendered by reviewassets, not authored here: the stop
// reason codes fill one skill and the rest of the contract the other.
func TestReviewSkillsCarryTheReviewContract(t *testing.T) {
	_, files := installGlobalClaude(t)
	contract, err := installedGlobalOptions().ReviewContract(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle := files[skillPath("lsh-review-lifecycle")]
	stopCodes := files[skillPath("lsh-review-stop-codes")]
	for _, line := range strings.Split(contract.Whole(), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		inLifecycle, inStop := strings.Contains(lifecycle, line), strings.Contains(stopCodes, line)
		if !inLifecycle && !inStop {
			t.Errorf("review contract line reaches no review skill: %.80q", line)
		}
	}
	if strings.Contains(files[rulePath("lsh-orchestrator.md")], strings.SplitN(contract.Whole(), "\n", 2)[0]) {
		t.Error("the always-loaded orchestrator rule carries the review contract")
	}
}
