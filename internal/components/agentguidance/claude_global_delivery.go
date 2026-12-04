package agentguidance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The user-global Claude delivery moves the orchestrator and routing guidance
// out of ~/.claude/CLAUDE.md into lsh-owned files: always-on invariants become
// rules (~/.claude/rules/lsh-*.md, loaded at launch like CLAUDE.md) and
// situational procedures become skills (~/.claude/skills/lsh-*/SKILL.md,
// loaded on demand). The split is a mechanical move: the text of every moved
// section is byte-identical to the rendered text it came from. Only the
// frontmatter of a skill and the pointer lines that replace a moved section
// (or an "On demand: ... read <module file>" line) are new.
//
// The module fragments of the orchestrator (see orchestrator_modules.go) still
// carve the former on-demand module bodies; those now fill skills instead of
// ~/.claude/lsh/orchestrator/*.md, which sync retires.

const (
	skillReviewLifecycle    = "lsh-review-lifecycle"
	skillReviewStopCodes    = "lsh-review-stop-codes"
	skillVerification       = "lsh-verification"
	skillWriterHandoff      = "lsh-writer-handoff"
	skillSkillDiscovery     = "lsh-skill-discovery"
	skillMaintenance        = "lsh-maintenance-workflows"
	skillBlockingPrompts    = "lsh-blocking-prompts"
	skillODDReference       = "lsh-odd-reference"
	skillODDFeatureTracking = "lsh-odd-feature-tracking"

	delegatedVerificationGateHeading = "#### Delegated Verification Gate"

	// verificationGateFacts is what the parent needs before it loads
	// lsh-verification: the three facts that decide whether the gate adds
	// anything. The tiers, occasions and bounds live in the skill.
	verificationGateFacts = "After a writer returns, run `lsh review assess --cwd <repo> --agent " + string(model.AgentClaudeCode) + " --json`. An independent verifier runs only for a change that names a high-risk item (`--escalate-item <1-6> --escalate-reason \"<one line>\"`); native review runs only when the assessment reports `review_due`; the user owns the review switch (`lsh review mode enable|disable|status`).\n\n"

	receiptDrivenHeading = "### Receipt-driven development is user-owned"

	// receiptSwitchFacts is what stays always-on for the review switch: who
	// owns it and the two commands that matter before the skill loads.
	receiptSwitchFacts = "The user owns the receipt-driven review switch (`lsh review mode enable|disable|status`; on by default, opt-out). Run `disable` when the user asks to stop, and never toggle it yourself. Its full rules are in the `lsh-review-lifecycle` skill.\n"

	// maxSkillBodyBytes is the budget of one skill body (about 5,000 tokens).
	maxSkillBodyBytes = 20000
	// maxSkillDescriptionChars is Claude Code's description limit.
	maxSkillDescriptionChars = 1536

	// legacyModuleDirRef only renders the module pointers that are rewritten
	// to skill pointers right after the split; no file is read from it.
	legacyModuleDirRef = "~/.claude/lsh/orchestrator"
)

// claudeGlobalSkillNames is the installed skill layout, in a stable order.
var claudeGlobalSkillNames = []string{
	skillReviewLifecycle, skillReviewStopCodes, skillVerification, skillWriterHandoff,
	skillSkillDiscovery, skillMaintenance, skillBlockingPrompts, skillODDReference, skillODDFeatureTracking,
}

// claudeGlobalRuleNames is the rule layout the orchestrator and routing own.
var claudeGlobalRuleNames = []string{claude.RuleOrchestrator, claude.RuleODD, claude.RuleSafety}

// ClaudeGlobalSkillNames lists the skill directories under ~/.claude/skills
// the user-global Claude delivery owns, for uninstall.
func ClaudeGlobalSkillNames() []string { return append([]string(nil), claudeGlobalSkillNames...) }

// ClaudeGlobalRuleNames lists the rule files under ~/.claude/rules the
// orchestrator and routing delivery owns, for uninstall.
func ClaudeGlobalRuleNames() []string { return append([]string(nil), claudeGlobalRuleNames...) }

// claudeGlobalSkillDescriptions say when to invoke each skill. Each starts with
// its trigger, the part the skill picker reads first.
var claudeGlobalSkillDescriptions = map[string]string{
	skillReviewLifecycle:    "Trigger: a change needs native review (lsh review assess reports review_due, or the user asks for a review), review consent, lens selection, capture, correction or acknowledgement comes up, or the user asks to stop or resume receipt-driven development. Holds the orchestrator's complete native review lifecycle: entry rule, the preferred driver lsh review run, lenses, the atomic lifecycle, capture and correction, consent and immutable inspection, delivery policy and concurrent reviewers.",
	skillReviewStopCodes:    "Trigger: a native review transition returns stop with a reason code. Lists every stop reason code with the continuation each one allows.",
	skillVerification:       "Trigger: a writer returned and the verification tier must be chosen (risk assessment, verifier occasions, correction bounds, verify handoff), choosing how to check a delegated change (native checking contract, normalization before candidate freeze), a verifier setup failing, proof that cannot be obtained, a verifier hitting a temporary quota failure, or several delegated units finishing together or going to an independent verifier.",
	skillWriterHandoff:      "Trigger: handing a unit to a bounded lsh-work writer or launching one, preparing Allowed edit surfaces, adjudicating an edit-surface request, or choosing the Agent model and effort of an ODD worker.",
	skillSkillDiscovery:     "Trigger: a request is skill-shaped or names a known workflow, a first delegation needs its skills resolved, or a subagent reports skill_resolution. Covers intent-driven skill discovery and the skill registry protocol.",
	skillMaintenance:        "Trigger: planning a bugfix in an unfamiliar flow, a conflict or dependency-marker cleanup, or an upgrade, rollback or other maintenance that a worker may not perform.",
	skillBlockingPrompts:    "Trigger: a tool or sub-agent returns a blocking prompt, menu or consent envelope that must be relayed to the user. Covers the lossless relay: the complete choice envelope, the native and plain-text routes, and answer validation.",
	skillODDReference:       "Trigger: ODD reference detail is needed while researching with external evidence, challenging an assumption, applying the test-first policy (RED, GREEN, differential check), or assessing review for a work-unit commit.",
	skillODDFeatureTracking: "Trigger: a large authorized implementation needs its feature document (lsh/tasks/<feature>.md) and Engram mirror, an interrupted feature resumes, an accepted change updates intent, or work-unit commits and the delivery strategy (chained PRs) are planned.",
}

// movedDetailReferences repoint the core's references to routing detail that
// moved from the routing block into skills.
var movedDetailReferences = []struct{ old, new string }{
	{"the applicable test-first policy and runner from `## Implementation Routing`",
		"the applicable test-first policy and runner from rule `lsh-odd.md`"},
	{"The ODD protocol and its test-first policy live under `## Implementation Routing`",
		"The ODD protocol and its test-first policy live in rule `lsh-odd.md`"},
	{"Use the ODD delivery strategy and work-unit boundaries under `## Implementation Routing`.",
		"Use the ODD delivery strategy and work-unit boundaries from rule `lsh-odd.md`."},
}

func repointMovedDetail(text string) string {
	for _, rewrite := range movedDetailReferences {
		text = strings.ReplaceAll(text, rewrite.old, rewrite.new)
	}
	return text
}

// fragmentSkill maps each orchestrator module fragment to the skill that now
// holds its body.
var fragmentSkill = map[string]string{
	"writer.handoff":        skillWriterHandoff,
	"writer.edit-surfaces":  skillWriterHandoff,
	"delegation.workflows":  skillMaintenance,
	"maintenance.rollback":  skillMaintenance,
	"verification.recovery": skillVerification,
	"verification.parallel": skillVerification,
	"skills.discovery":      skillSkillDiscovery,
	"skills.registry":       skillSkillDiscovery,
}

// verificationKeeper names the pointer that stays for skill lsh-verification:
// the Native Checking Contract stub, not a module fragment.
const verificationKeeper = "verification.native"

// foldedFragments are the fragments whose own heading and pointer are dropped
// from the core because an earlier pointer already names their skill. The value
// is the heading stub that precedes the pointer.
var foldedFragments = map[string]string{
	"writer.edit-surfaces":  "### Allowed edit surfaces",
	"verification.recovery": "### Verifier recovery and proportionality",
	"verification.parallel": "### Parallel review protocol",
	"skills.registry":       "### Skill Registry Protocol",
	"maintenance.rollback":  "### Worker-prohibited maintenance or rollback",
}

// mergedTriggers is the single trigger sentence of a pointer that absorbed
// folded triggers, keyed by the pointer's own first trigger. Every folded
// trigger stays, written as one list.
var mergedTriggers = map[string]string{
	"you hand a unit to a bounded writer or launch one":                                    "you prepare or hand a unit to a bounded writer, launch one, adjudicate its edit-surface request (relay only human-owned scope), or check which `model` and `effort` an ODD worker launch uses",
	"you plan a bugfix with an unfamiliar flow or a conflict or dependency-marker cleanup": "you plan a bugfix with an unfamiliar flow, a conflict or dependency-marker cleanup, or an upgrade, rollback or other maintenance a worker is prohibited from doing",
	"review or functional verification applies to a change":                                "review or functional verification applies to a change, a verifier setup fails, proof cannot be obtained, a verifier hits a temporary quota failure, an auxiliary gate looks disproportionate, several delegated units finish together, or you hand a unit to an independent verifier",
	"a request is skill-shaped or names a known workflow":                                  "a request is skill-shaped or names a known workflow, you resolve skills before a first delegation, or a subagent reports skill_resolution",
}

// joinTriggers states every trigger of one pointer: the first, then each
// folded one. Folded triggers use the mergedTriggers sentence.
func joinTriggers(first string, folded []string) string {
	if len(folded) == 0 {
		return first
	}
	if merged, ok := mergedTriggers[first]; ok {
		return merged
	}
	return strings.Join(append([]string{first}, folded...), "; ")
}

// removeFoldedStub drops the heading stub of a folded pointer, with the blank
// line that follows it, and reports whether the stub was present.
func removeFoldedStub(core, heading, pointer string) (string, bool) {
	stub := heading + "\n\n" + pointer
	start := strings.Index(core, stub)
	if start < 0 {
		return core, false
	}
	end := start + len(stub)
	if strings.HasPrefix(core[end:], "\n") {
		end++
	}
	return core[:start] + core[end:], true
}

// oddBulletSkill routes each bullet of the "Organic Driven Development"
// reference section by its opening words. A bullet with no entry fails the
// split, so a reworded or new bullet is a reviewed edit here.
var oddBulletSkill = []struct{ prefix, skill string }{
	{"- Research is optional and offered only", skillODDReference},
	{"- Frame the problem before building", skillODDReference},
	{"- When a question needs outside evidence", skillODDReference},
	{"- Research returns concise findings", skillODDReference},
	{"- Run at most one scoped, independent, read-only challenge", skillODDReference},
	{"- Validate consequential premises", skillODDReference},
	{"- Task size follows the Task Size section", skillODDFeatureTracking},
	{"- Treat about 400 authored changed lines", skillODDFeatureTracking},
	{"- Keep the feature in `lsh/tasks/<feature-name>.md`", skillODDFeatureTracking},
	{"- An accepted user, review or verification change", skillODDFeatureTracking},
	{"- Read both writes back", skillODDFeatureTracking},
	{"- To resume, call `mem_context`", skillODDFeatureTracking},
	{"- Before implementation or resume", skillODDFeatureTracking},
	{"- Edge probe:", skillODDFeatureTracking},
	{"- Cold read, for large tracked features only", skillODDFeatureTracking},
	{"- Plan check, for large tracked features only", skillODDFeatureTracking},
	{"- Pause handoff:", skillODDFeatureTracking},
	{"- Apply one default test-first policy", skillODDReference},
	{"- Keep the existing native risk selection", skillODDReference},
	{"- Keep the applicable functional verification", skillODDReference},
	{"- Delivery follows work units", skillODDFeatureTracking},
	{"- When review is enabled, start from the existing native", skillODDReference},
}

type claudeGlobalFile struct{ name, content string }

// claudeGlobalFiles is the rendered user-global Claude delivery.
type claudeGlobalFiles struct {
	rules  []claudeGlobalFile // file name under ~/.claude/rules
	skills []claudeGlobalFile // skill name; content is the complete SKILL.md
}

func skillPointer(reason, skill string) string {
	return "On demand: when " + reason + ", invoke skill `" + skill + "`.\n"
}

// stubSection is what stays in a rule where a section moved to a skill: its
// heading and one pointer line.
func stubSection(heading, pointer string) string {
	return heading + "\n\n" + strings.TrimRight(pointer, "\n") + "\n"
}

// cutBlock removes content[start:end] and puts replacement in its place. It
// returns the removed bytes with trailing newlines trimmed.
func cutBlock(content string, start, end int, replacement string) (string, string) {
	moved := strings.TrimRight(content[start:end], "\n")
	return content[:start] + replacement + content[end:], moved
}

// blockByHeading cuts the block that opens at heading and ends before the next
// heading of the same or a higher level.
func blockByHeading(content, heading, pointer string) (string, string, error) {
	start, end, ok := headingBlockBounds(content, heading)
	if !ok {
		return "", "", fmt.Errorf("claude global split anchor drifted: %q", heading)
	}
	rest, moved := cutBlock(content, start, end, stubSection(heading, pointer)+"\n")
	return rest, moved, nil
}

// cutHeadingBlock removes the block that opens at heading, stub included, and
// returns the removed text.
func cutHeadingBlock(content, heading string) (string, string, error) {
	start, end, ok := headingBlockBounds(content, heading)
	if !ok {
		return "", "", fmt.Errorf("claude global split anchor drifted: %q", heading)
	}
	rest, moved := cutBlock(content, start, end, "")
	return rest, moved, nil
}

// buildClaudeGlobalFiles splits the annotated-orchestrator bundle and the
// routing text into rules and skills. routing excludes the remote
// authorization block, which becomes its own rule.
func buildClaudeGlobalFiles(bundle orchestratorModuleBundle, routing string) (claudeGlobalFiles, error) {
	core := bundle.core
	skillBodies := map[string][]string{}
	add := func(skill, body string) { skillBodies[skill] = append(skillBodies[skill], body) }

	// 1. The module pointers now name skills, and the module bodies fill them.
	specs := map[string]orchestratorFragmentSpec{}
	for _, spec := range orchestratorFragmentSpecs {
		specs[spec.id] = spec
	}
	// One pointer per skill: a fragment listed in foldedFragments loses its
	// heading and pointer, and its trigger joins the pointer that comes first
	// for the same skill, so the skill is named once.
	keeper := map[string]string{} // skill -> id of the fragment whose pointer stays
	for _, fragment := range bundle.fragments {
		if _, folded := foldedFragments[fragment.id]; folded {
			continue
		}
		if skill := fragmentSkill[fragment.id]; keeper[skill] == "" {
			keeper[skill] = fragment.id
		}
	}
	folded := map[string][]string{} // keeper id (or verificationKeeper) -> folded triggers
	for _, fragment := range bundle.fragments {
		fold, ok := foldedFragments[fragment.id]
		if !ok {
			continue
		}
		into := keeper[fragmentSkill[fragment.id]]
		if fragmentSkill[fragment.id] == skillVerification {
			into = verificationKeeper
		}
		if into == "" {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split: fragment %q has no pointer to fold into", fragment.id)
		}
		if strings.Count(core, fragment.pointer) != 1 {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: pointer of fragment %q", fragment.id)
		}
		var removed bool
		if core, removed = removeFoldedStub(core, fold, fragment.pointer); !removed {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: %q", fold)
		}
		folded[into] = append(folded[into], specs[fragment.id].reason)
	}
	for _, fragment := range bundle.fragments {
		skill, ok := fragmentSkill[fragment.id]
		if !ok {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split: fragment %q has no skill", fragment.id)
		}
		if _, isFolded := foldedFragments[fragment.id]; isFolded {
			continue
		}
		if strings.Count(core, fragment.pointer) != 1 {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: pointer of fragment %q", fragment.id)
		}
		core = strings.Replace(core, fragment.pointer, skillPointer(joinTriggers(specs[fragment.id].reason, folded[fragment.id]), skill), 1)
	}
	// Detail that the core says lives "under `## Implementation Routing`" now
	// lives in a skill; only these references are rewritten to name it.
	core = repointMovedDetail(core)

	// 2. Whole sections that leave the always-on core.
	var err error
	var blocking, gate, checking, contract string
	if core, blocking, err = blockByHeading(core, "### Lossless Blocking Prompts",
		skillPointer("a tool or sub-agent returns a blocking prompt or menu", skillBlockingPrompts)); err != nil {
		return claudeGlobalFiles{}, err
	}
	// The gate and the Native Checking Contract both fill lsh-verification, so
	// the skill is named once: the gate keeps the decisive facts and the merged
	// trigger, and the checking contract leaves without a stub of its own.
	if core, gate, err = blockByHeading(core, delegatedVerificationGateHeading,
		verificationGateFacts+skillPointer(joinTriggers("review or functional verification applies to a change", folded[verificationKeeper]), skillVerification)); err != nil {
		return claudeGlobalFiles{}, err
	}
	if core, checking, err = cutHeadingBlock(core, "#### Native Checking Contract"); err != nil {
		return claudeGlobalFiles{}, err
	}
	start, end, ok := sectionBounds(core, reviewExecutionHeading+"\n", reviewExecutionNextHeading)
	if !ok {
		return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: %q", reviewExecutionHeading)
	}
	core, contract = cutBlock(core, start, end, stubSection(reviewExecutionHeading,
		skillPointer("you assess a change for review, enter a native review, relay review consent, capture a review result or correct a finding", skillReviewLifecycle)+
			skillPointer("a review transition returns a `stop`", skillReviewStopCodes))+"\n")

	const stopHeading = "### Continue after a stop reason code"
	stopStart, stopEnd, ok := headingBlockBounds(contract, stopHeading)
	if !ok {
		return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: %q", stopHeading)
	}
	lifecycle, stopCodes := cutBlock(contract, stopStart, stopEnd,
		stubSection(stopHeading, skillPointer("a review transition returns `stop`", skillReviewStopCodes))+"\n")

	// 3. The routing block: reference detail and worker assignments move.
	oddHeading := "### Organic Driven Development"
	oddStart, oddEnd, ok := headingBlockBounds(routing, oddHeading)
	if !ok {
		return claudeGlobalFiles{}, fmt.Errorf("claude global split anchor drifted: %q", oddHeading)
	}
	var reference, tracking []string
	for _, line := range strings.Split(strings.TrimRight(routing[oddStart:oddEnd], "\n"), "\n")[1:] {
		switch {
		case strings.TrimSpace(line) == "":
		case !strings.HasPrefix(line, "- "):
			reference = append(reference, line)
		default:
			skill := ""
			for _, bullet := range oddBulletSkill {
				if strings.HasPrefix(line, bullet.prefix) {
					skill = bullet.skill
					break
				}
			}
			switch skill {
			case skillODDReference:
				reference = append(reference, line)
			case skillODDFeatureTracking:
				tracking = append(tracking, line)
			default:
				return claudeGlobalFiles{}, fmt.Errorf("claude global split: unrouted ODD bullet %.60q", line)
			}
		}
	}
	if len(reference) == 0 || len(tracking) == 0 {
		return claudeGlobalFiles{}, fmt.Errorf("claude global split: empty ODD reference or tracking section")
	}
	oddStub := stubSection(oddHeading,
		skillPointer("you research, apply the test-first policy or assess review for a commit", skillODDReference)+
			skillPointer("a large authorized implementation needs its feature document, a feature is resumed or work-unit commits and delivery are planned", skillODDFeatureTracking))
	routing = routing[:oddStart] + oddStub + "\n" + routing[oddEnd:]
	add(skillODDReference, oddHeading+"\n\n"+strings.Join(withBlankLines(reference), "\n"))
	add(skillODDFeatureTracking, "### Organic Driven Development: feature tracking and delivery\n\n"+strings.Join(tracking, "\n"))

	var receipt string
	if routing, receipt, err = blockByHeading(routing, receiptDrivenHeading,
		receiptSwitchFacts); err != nil {
		return claudeGlobalFiles{}, err
	}

	const assignHeading = "### Claude ODD worker assignments"
	var assignments string
	if routing, assignments, err = blockByHeading(routing, assignHeading,
		"Which `model` and `effort` an ODD worker launch uses is covered by the writer handoff pointer in `lsh-orchestrator.md`."); err != nil {
		return claudeGlobalFiles{}, err
	}

	// 4. Skill bodies, critical part first.
	add(skillBlockingPrompts, blocking)
	add(skillReviewLifecycle, lifecycle)
	add(skillReviewLifecycle, receipt)
	add(skillReviewStopCodes, stopCodes)
	add(skillVerification, gate)
	add(skillVerification, checking)
	for _, fragment := range bundle.fragments {
		add(fragmentSkill[fragment.id], "## "+fragment.title+"\n\n"+repointMovedDetail(strings.TrimRight(fragment.body, "\n")))
	}
	add(skillWriterHandoff, assignments)

	var files claudeGlobalFiles
	for _, name := range claudeGlobalSkillNames {
		body := strings.Join(skillBodies[name], "\n\n")
		if strings.TrimSpace(body) == "" {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split: skill %q has no body", name)
		}
		if len(body) > maxSkillBodyBytes {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split: skill %q body is %d bytes, over the %d byte budget", name, len(body), maxSkillBodyBytes)
		}
		description := claudeGlobalSkillDescriptions[name]
		if len(description) > maxSkillDescriptionChars {
			return claudeGlobalFiles{}, fmt.Errorf("claude global split: skill %q description is over %d characters", name, maxSkillDescriptionChars)
		}
		files.skills = append(files.skills, claudeGlobalFile{name: name,
			content: "---\nname: " + name + "\ndescription: " + strconv.Quote(description) + "\n---\n\n" + body + "\n"})
	}

	files.rules = []claudeGlobalFile{
		{claude.RuleOrchestrator, strings.TrimSpace(core) + "\n"},
		{claude.RuleODD, strings.TrimSpace(routing) + "\n"},
		{claude.RuleSafety, InjectRemoteAuthorization("")},
	}
	return files, nil
}

// withBlankLines separates the bullets and paragraphs of a section the way the
// rendered section does: a blank line after each paragraph, none between bullets.
func withBlankLines(lines []string) []string {
	out := make([]string, 0, len(lines)+2)
	for i, line := range lines {
		out = append(out, line)
		if !strings.HasPrefix(line, "- ") && i+1 < len(lines) {
			out = append(out, "")
		}
	}
	return out
}

// claudeGlobalPaths lists, without touching the disk, every file the
// user-global Claude delivery may change under homeDir: the rules, the skills
// and the legacy module files and ledger it retires. CLAUDE.md is separate.
func claudeGlobalPaths(homeDir string) []string {
	var paths []string
	for _, name := range claudeGlobalRuleNames {
		paths = append(paths, claude.RulePath(homeDir, name))
	}
	skillsDir := (&claude.Adapter{}).SkillsDir(homeDir)
	for _, name := range claudeGlobalSkillNames {
		paths = append(paths, filepath.Join(skillsDir, name, "SKILL.md"))
	}
	return paths
}

// commitClaudeGlobalFiles writes the rules and skills, then migrates the old
// delivery: the orchestrator and routing blocks leave CLAUDE.md (user text
// around them stays) and the legacy module files and ledger are retired. The
// replacements exist before anything is removed. Install and sync snapshot
// every path of the delivery, so a failure rolls back with the run.
func commitClaudeGlobalFiles(homeDir string, files claudeGlobalFiles) (Result, error) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		return Result{}, err
	}
	// An unreadable or malformed legacy ledger refuses the whole delivery
	// before any file is written.
	retire, err := planLegacyClaudeModuleRetirement(homeDir)
	if err != nil {
		return Result{}, err
	}
	var result Result
	record := func(changed bool, path string) {
		if changed {
			result.Changed = true
			result.Files = append(result.Files, path)
		}
	}
	for _, rule := range files.rules {
		written, path, err := claude.WriteRule(homeDir, rule.name, rule.content)
		if err != nil {
			return result, fmt.Errorf("write rule %q: %w", rule.name, err)
		}
		record(written.Changed, path)
	}
	for _, skill := range files.skills {
		path := filepath.Join(adapter.SkillsDir(homeDir), skill.name, "SKILL.md")
		written, err := filemerge.WriteFileAtomic(path, []byte(skill.content), 0o644)
		if err != nil {
			return result, fmt.Errorf("write skill %q: %w", skill.name, err)
		}
		record(written.Changed, path)
	}

	changed, path, err := claude.RemovePromptSections(homeDir, OrchestratorSectionID, RoutingSectionID, "remote-authorization")
	if err != nil {
		return result, fmt.Errorf("migrate orchestrator blocks out of CLAUDE.md: %w", err)
	}
	record(changed, path)

	retired, err := retire()
	result.Changed = result.Changed || len(retired) > 0
	result.Files = append(result.Files, retired...)
	return result, err
}

// planLegacyClaudeModuleRetirement preflights retiring the hash-owned module
// files under ~/.claude/lsh/orchestrator and their ledger, when the ledger
// exists, and returns the step that performs it and reports the paths it
// changed. Modified or unowned files stay.
func planLegacyClaudeModuleRetirement(homeDir string) (func() ([]string, error), error) {
	configDir, _, present, err := globalModuleLedger(homeDir, model.AgentClaudeCode)
	if err != nil {
		return nil, err
	}
	if !present {
		return func() ([]string, error) { return nil, nil }, nil
	}
	plan, err := prepareOrchestratorModuleRemoval(configDir)
	if err != nil {
		return nil, err
	}
	return func() ([]string, error) {
		if err := plan.stage(); err != nil {
			return nil, err
		}
		if err := plan.finalize(); err != nil {
			return nil, errors.Join(fmt.Errorf("retire legacy orchestrator modules: %w", err), plan.restore())
		}
		// The directories the modules lived in go away only when empty; an
		// edited module the retirement kept leaves them in place.
		moduleDir := filepath.Dir(plan.ledgerPath)
		_ = os.Remove(moduleDir)
		_ = os.Remove(filepath.Dir(moduleDir))
		return append(append([]string(nil), plan.retire...), plan.ledgerPath), nil
	}, nil
}
