package agentguidance

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Full delegation is a text variant of the Claude routing block and
// orchestrator. It REPLACES the organic "small work inline" rules instead of
// adding to them; the zero value of every option keeps rendering the organic
// text byte for byte. Each edit anchors on exact organic text and fails loudly
// when that text drifts, so a half-spliced prompt that mixes "implement inline"
// with "never implement" can never ship.

// fullDelegationNeverImplement is the one block that states the mode.
const fullDelegationNeverImplement = "You are a COORDINATOR in full delegation mode: you never implement. Every authorized mutation of repository content of any kind (source, tests, docs, fixtures, configuration) goes to a bounded `lsh-work` writer launched with `## Allowed edit surfaces`, whatever its size. If no writer can run, report that blocker; never edit a file yourself. Never change the orchestrator mode yourself (`lsh orchestrator mode`); only the user does.\n\n" +
	"What stays yours: authorize, explore for routing, decide, ask, track (feature documents), commit, verify, report. Reads, `git` state checks and the spot check are yours. Maintain one thin conversation thread and synthesize results for the user."

// fullDelegationWriterFragment is the on-demand writer handoff card.
const fullDelegationWriterFragment = "writer.handoff"

const fullDelegationCard = `Handoff: pass the task by reference, never by paraphrase. Name the feature document, the task and its specs (` + "`Spec: lsh/tasks/<feature>.md, T2, S3-S4`" + `), tell the writer to read until ` + "`## Log`" + `, and ask which ` + "`S#`" + ` it covered; without a feature document include the user's request verbatim. Write the handoff in English and never translate, condense or paraphrase the user's requirements; keep exact quotes, UI copy, error messages, filenames and commands in their original language.

Launch:

- Pass the resolved skill paths under ` + "`## Skills to load before work`" + `; the child reads them first.
- A child must be able to do the task it is given: never give a read-only explorer shell work. With no qualified writer, report the capability gap; never do the work yourself instead.
- Every launch carries ` + "`## Allowed edit surfaces`" + `, a test-first policy with its runner, the exact ` + "`## Verification`" + ` commands and the ` + "`## Known environmental failures`" + ` when any.
- Name the existing helpers a writer must reuse for shared state and the invariants they keep (ordering, uniqueness, validation, normalization); units built in parallel cannot see each other.
- Forward the test-first differential check (PRESERVE) to the writer.
- You own git: writers never commit, push, or run repository-wide formatters, generators or installs.
- Independent units with disjoint edit surfaces launch together in one turn; units needing the same file run one at a time or in isolated worktrees. Continue a progressing writer instead of launching a new one per fix.`

type textEdit struct{ old, new string }

type lineEdit struct {
	re   *regexp.Regexp
	repl string
}

// applyTextEdits replaces every exact anchor and reports the first one missing.
func applyTextEdits(content string, edits []textEdit) (string, error) {
	for _, edit := range edits {
		if !strings.Contains(content, edit.old) {
			return "", fmt.Errorf("full delegation anchor drifted: %q", edit.old)
		}
		content = strings.ReplaceAll(content, edit.old, edit.new)
	}
	return content, nil
}

func applyLineEdits(content string, edits []lineEdit) (string, error) {
	for _, edit := range edits {
		if !edit.re.MatchString(content) {
			return "", fmt.Errorf("full delegation anchor drifted: %s", edit.re)
		}
		content = edit.re.ReplaceAllString(content, edit.repl)
	}
	return content, nil
}

var fullDelegationRoutingTextEdits = []textEdit{
	{"close every code change, small path or delegated, with", "close every code change with"},
	{"Explore only for a map you need to decide or route, never to read files you will read anyway before writing inline.", "Explore only for a map you need to decide or route; the writer reads whatever it will edit."},
	{"Small work stays inline and creates no durable task artifacts.", "Task Size decides tracking and risk, never who writes; small work creates no durable task artifacts."},
	{"Route each task through the smallest useful topology below, honoring its delegation triggers when their conditions truly hold, with the default", "Route every task to a bounded `lsh-work` writer, with the default"},
	{"A large task gets tracking; it gets a writer only by the Writer trigger, otherwise the parent works inline.", "A large task gets tracking; neither size nor tracking decides who writes."},
	{"route work for the requested outcome with the smallest useful topology. Every authorized change takes exactly one implementation route: direct inline or delegated direct.", "every authorized change of repository content takes one route: a bounded `lsh-work` writer, whatever its size."},
	{"- File count, changed lines, size, or perceived risk alone never forces a heavier route.", "- File count, changed lines, size, or perceived risk never decide who writes."},
	{" Never explore to read files you will read anyway before writing inline.", " Reading that prepares a write belongs in the writer's prompt."},
	{"exceeds the inline batch budget", "exceeds one bounded read batch"},
	{"Otherwise whoever made the change runs its focused test and suite inline, small tasks included.", "Otherwise the writer runs the focused test and suite and you re-run one reported command as the spot check."},
	{"a shared file has one owner or the parent edits it at the end;", "a shared file has one owner writer;"},
	{"Whoever writes, inline or delegated, reuses the existing function", "The writer reuses the existing function"},
	{"- These triggers only choose between direct inline and delegated direct inside the organic flow.", "- These triggers apply inside the organic flow."},
	{"Use this flow for direct and delegated work.", "Use this flow for every change."},
	{"route (inline or delegated), status", "writer, status"},
	{"keep implementing organically through direct inline or delegated direct:", "keep working through the ODD protocol and bounded writers:"},
}

var fullDelegationRoutingLineEdits = []lineEdit{
	{regexp.MustCompile(`(?m)^Small path: work inline\..*\n`), "Small work gets no feature document, mirror, or commits unless the user asks; a todo list is optional; a bounded writer still makes the change and runs its focused test and suite.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Direct inline:\*\* .*\((\d+) maximum\), at most (\d+) calls and approximately (\d+)k tokens of evidence\..*\n`),
		"- **Coordinator work:** you authorize, explore for routing, decide, ask, track, commit, verify and report; decide or verify with one parallel batch ($1 maximum), at most $2 calls and approximately ${3}k tokens of evidence, using bounded search/line ranges, not whole large files. Every authorized change of repository content goes to a bounded `lsh-work` writer, whatever its size.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Delegated direct:\*\* .*more than (approximately \d+ sequential lookups) takes.*\n`),
		"- **Writer and explorer:** understanding that needs more evidence or more than $1 takes one read-only explorer, then task size is re-evaluated; each unit of behavior goes to one bounded writer.\n"},
	{regexp.MustCompile(`(?m)^- These are implementation routes.*\n`), ""},
	{regexp.MustCompile(`(?m)^Each trigger holds only when.*\n`), "Each trigger holds only when its condition truly holds, and only then is it mandatory, not advisory. When one fires, stop and delegate through the runtime's subagent mechanism before continuing. Delegation keeps the parent context thin enough to orchestrate; it does not slow the work down.\n\n"},
	{regexp.MustCompile(`(?m)^- \*\*Writer trigger:\*\*.*\n`), "- **Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer, whatever its size: one writer per unit of behavior, its code, tests, and docs together, never split across writers and never launched while a unit it depends on still runs. Independent units with disjoint edit surfaces launch together in one turn. If no writer can run, report that blocker; never edit a file yourself.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Preparation trigger:\*\*.*\n`), "- **Preparation trigger:** reading that prepares a write, and broad research or context compression, belongs in the writer's prompt or a read-only explorer, not in the parent context.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Route declaration:\*\*.*\n`), "- **Route declaration:** for large work, record the writer and the trigger evidence per task in the feature document, so skipped delegation is observable instead of silent.\n"},
}

// projectFullDelegationRouting turns the organic routing block of one runtime
// into its full delegation form.
func projectFullDelegationRouting(organic string) (string, error) {
	out, err := applyTextEdits(organic, fullDelegationRoutingTextEdits)
	if err != nil {
		return "", err
	}
	return applyLineEdits(out, fullDelegationRoutingLineEdits)
}

var fullDelegationOrchestratorTextEdits = []textEdit{
	{"- Small request: do it directly.", "- Small request: one bounded writer does it; you keep the thread thin."},
	{"Delegation follows named reasons, never size or complexity alone.", "Task Size decides tracking and risk, never who writes."},
	{"were written inline, run one independent verifier", "were written by writers, run one independent verifier"},
	{", and the parent never explores files it will read anyway before writing inline.", ", and the parent never reads a file only to write it itself."},
	{"- Delegate a writer only for a named reason; parallel writers follow the **Parallel writers** rule under `## Implementation Routing`.", "- Every writer is a bounded `lsh-work` launch; parallel writers follow the **Parallel writers** rule under `## Implementation Routing`."},
	{"- Avoid delegation for truly local one-file fixes, quick state checks, and already-understood mechanical edits.", "- Quick state checks (`git`, `gh`) and the spot check stay with you; every file edit, however small, goes to a writer."},
	{"fix inline only if small and clear; else launch a bounded writer with", "launch a bounded writer with"},
	{"parent implements authorized fixes + tests inline (a writer only for a named reason)", "a bounded writer implements authorized fixes + tests"},
	{"parent or writer resolves inside the active scope", "a bounded writer resolves inside the active scope"},
	{"parent applies only confirmed recovery steps", "a bounded writer applies only confirmed recovery steps"},
}

var fullDelegationCoreRole = regexp.MustCompile(`(?m)^You orchestrate and work inline by default.*\n`)

const fullDelegationLadder = "### Work Routing Ladder\n\n" +
	"In full delegation there is one route: a bounded `lsh-work` writer per unit of behavior. Exploration goes to a read-only `lsh-explore` only when you need the map to decide or route, and a named high-risk item adds an independent `lsh-verify`. The ODD protocol and its test-first policy live under `## Implementation Routing`.\n\n" +
	"Default pattern for authorized implementation:\n\n```text\nparent clarifies and checks git → read-only explorer maps what the parent needs → bounded writer implements + tests → parent spot-checks and reports\n```\n\n" +
	"With independent units, their writers launch together, followed by one seam check.\n\n"

const fullDelegationRules = "### Delegation Rules\n\n" +
	"These rules select who acts, not the implementation method. In full delegation every authorized change goes to a bounded writer; the Task Size section in the routing block decides tracking and risk, never who writes.\n\n" +
	"Core principle: **you coordinate and keep the context thin; writers change the repository.**\n\n" +
	"| Action | You | Delegated worker |\n|--------|-----|------------------|\n" +
	"| Decide/verify within one bounded read batch | ✅ | — |\n" +
	"| Understanding beyond the evidence budget, or long sequential exploration | — | ✅ one read-only explorer, then re-evaluate task size |\n" +
	"| Write any repository content (source, tests, docs, fixtures, configuration), whatever its size | — | ✅ one bounded `lsh-work` writer per unit |\n" +
	"| Bash for state (`git`, `gh`) | ✅ | — |\n" +
	"| Focused test and suite of the change being made | spot check of one reported command | ✅ the writer runs them |\n" +
	"| High-risk change, or long suites, builds, installs, or native review actions of a large task | — | ✅ independent verifier or fresh per-action worker |\n\n" +
	"Use Claude Code's native Agent/Task mechanism. The orchestrator launches explorers, writers and verifiers with Agent `subagent_type` `lsh-explore`, `lsh-work` and `lsh-verify`, and Judgment Day fixes with `lsh-fix`; these are installed named agents. Launch these agents without `model` or `effort` parameters: a per-invocation value overrides the agent's frontmatter, and the frontmatter pins them (see the Claude ODD worker assignments table).\n\n" +
	"Pass the authorized edit surfaces, acceptance criteria, the applicable test-first policy and runner from `## Implementation Routing`, applicable verification commands, and relevant prior context explicitly to bounded implementation workers. Workers preserve unrelated working-tree changes and return observed outcomes and checks.\n\n" +
	"{{CARD}}\n\n" +
	"#### Delegation Triggers\n\n" +
	"These are parent-orchestrator routing boundaries. Do not pass these rules to child agents as permission to orchestrate.\n\n" +
	"1. **Evidence budget rule**: decide or verify with one parallel batch, at most 3 calls and approximately 10k tokens. Use bounded search/line ranges, not whole large files.\n" +
	"2. **Mapping rule**: understanding that needs more evidence or more than approximately 3 sequential lookups requires one read-only explorer; with its handoff, re-evaluate task size. Return at most approximately 2k tokens with path:line evidence and one parent spot check. Do not reread the entire mapped evidence.\n" +
	"   - Keep parent bash output bounded to counts, --stat, tail, or summaries. On a large task, delegate long suites and builds; return concise observed results, including failures.\n" +
	"   - The context backstop is mechanical: a hook measures the parent transcript usage and emits a \"Context backstop\" notice when it crosses approximately 150k parent-context tokens; when you see that notice, delegate the next bounded multi-step unit (its reads, edits, and checks) to `lsh-work` with a short handoff, while single small edits and state checks stay inline.\n" +
	"3. **Write rule**: every authorized mutation of repository content goes to a bounded `lsh-work` writer, whatever its size: one writer per unit of behavior, its code, tests, and docs together, never split across writers and never launched while a unit it depends on still runs. Independent units with disjoint edit surfaces launch together in one turn. Reading that prepares a write belongs in the writer's prompt. If no writer can run, report that blocker; never edit a file yourself.\n" +
	"4. **Per-action rule**: tests, builds, installs, and native review actors may use fresh workers.\n" +
	"5. **Verification rule**: the writer runs the authorized checks and reports `<command>: <observed result>`; you re-run one reported command as the spot check. Only a change that names a Task Size high-risk item gets an independent verifier; a native tier, an unclear or failed assessment, and the writer's model or effort never add one by themselves.\n\n"

// fragmentBlock wraps body in module fragment markers when annotating, so the
// card can move into an on-demand module; the public render carries it inline.
func fragmentBlock(id, body string, annotate bool) string {
	if !annotate {
		return body
	}
	return "<!-- lsh-orchestrator-fragment:" + id + ":start -->\n" + body + "\n<!-- lsh-orchestrator-fragment:" + id + ":end -->"
}

// projectFullDelegationOrchestrator turns the expanded Claude orchestrator into
// its full delegation form. annotate keeps the module fragment markers.
func projectFullDelegationOrchestrator(content string, annotate bool) (string, error) {
	var err error
	if content, err = applyTextEdits(content, fullDelegationOrchestratorTextEdits); err != nil {
		return "", err
	}
	if !fullDelegationCoreRole.MatchString(content) {
		return "", fmt.Errorf("full delegation anchor drifted: %s", fullDelegationCoreRole)
	}
	content = fullDelegationCoreRole.ReplaceAllLiteralString(content, fullDelegationNeverImplement+"\n")

	start, end, ok := sectionBounds(content, "### Delegation Rules\n", "Delegated Verification Gate (MANDATORY)")
	if !ok {
		return "", fmt.Errorf("full delegation anchor drifted: Delegation Rules section")
	}
	rules := strings.Replace(fullDelegationRules, "{{CARD}}", fragmentBlock(fullDelegationWriterFragment, fullDelegationCard, annotate), 1)
	content = content[:start] + rules + content[end:]

	start, end, ok = sectionBounds(content, "### Work Routing Ladder\n", "Canonical Lightweight Workflows")
	if !ok {
		return "", fmt.Errorf("full delegation anchor drifted: Work Routing Ladder section")
	}
	return content[:start] + fullDelegationLadder + content[end:], nil
}

// orchestratorFragmentSpecsFor returns the module fragments of one mode: full
// delegation drops the inline ladder and adds the writer handoff card.
func orchestratorFragmentSpecsFor(fullDelegation bool) []orchestratorFragmentSpec {
	if !fullDelegation {
		return orchestratorFragmentSpecs
	}
	specs := make([]orchestratorFragmentSpec, 0, len(orchestratorFragmentSpecs))
	for _, spec := range orchestratorFragmentSpecs {
		if spec.id == "delegation.ladder" {
			specs = append(specs, orchestratorFragmentSpec{id: fullDelegationWriterFragment, title: "Writer handoff and launch", reason: "you hand a unit to a bounded writer or launch one"})
			continue
		}
		specs = append(specs, spec)
	}
	return specs
}

// fullDelegationApplies reports whether the variant renders: Claude only.
func fullDelegationApplies(agent model.AgentID, requested bool) bool {
	return requested && agent == model.AgentClaudeCode
}
