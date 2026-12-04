package agentguidance

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Full delegation is a text variant of the Claude routing block. It REPLACES
// the organic "small work inline" rules instead of adding to them; the zero
// value of the option keeps rendering the organic text byte for byte. Each edit
// anchors on exact organic text and fails loudly when that text drifts, so a
// half-spliced prompt that mixes "implement inline" with "never implement" can
// never ship. The orchestrator is authored as full delegation directly and has
// no projection; only the routing block still goes through these edits.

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
	{"(the Direct inline bullet below)", "(the Evidence budget bullet below)"},
	{"close every code change, small path or delegated, with", "close every code change with"},
	{"Explore only for a map you need to decide or route, never to read files you will read anyway before writing inline.", "Explore only for a map you need to decide or route; the writer reads whatever it will edit."},
	{"Small work stays inline and creates no durable task artifacts.", "Task Size decides tracking and risk, never who writes; small work creates no durable task artifacts."},
	{"Route each task through the smallest useful topology below, honoring its delegation triggers when their conditions truly hold, with the default", "Route every task to a bounded `lsh-work` writer, with the default"},
	{"A large task gets tracking; it gets a writer only by the Writer trigger, otherwise the parent works inline.", "A large task gets tracking; neither size nor tracking decides who writes."},
	{"route work for the requested outcome with the smallest useful topology. Every authorized change takes exactly one implementation route: direct inline or delegated direct.", "the Delegation Triggers below decide who acts."},
	{"- File count, changed lines, size, or perceived risk alone never forces a heavier route.", "- File count, changed lines, size, or perceived risk never decide who writes."},
	{"exceeds the inline batch budget", "exceeds one bounded read batch"},
	{"Otherwise whoever made the change runs its focused test and suite inline, small tasks included.", "Otherwise the writer runs the focused test and suite and you re-run one reported command as the spot check."},
	{"a shared file has one owner or the parent edits it at the end;", "a shared file has one owner writer;"},
	{"Whoever writes, inline or delegated, reuses the existing function", "The writer reuses the existing function"},
	{", while single small edits and state checks stay inline.", ", while state checks stay with you."},
	{"- These triggers only choose between direct inline and delegated direct inside the organic flow.", "- These triggers apply inside the organic flow."},
	{"Use this flow for direct and delegated work.", "Use this flow for every change."},
	{"route (inline or delegated), status", "writer, status"},
	{"keep implementing organically through direct inline or delegated direct:", "keep working through the ODD protocol and bounded writers:"},
}

var fullDelegationRoutingLineEdits = []lineEdit{
	{regexp.MustCompile(`(?m)^Small path: work inline\..*\n`), "Small work gets no feature document, mirror, or commits unless the user asks; a todo list is optional; a bounded writer still makes the change and runs its focused test and suite.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Direct inline:\*\* .*\((\d+) maximum\), at most (\d+) calls and approximately (\d+)k tokens of evidence\..*\n`),
		"- **Evidence budget:** decide or verify with one parallel batch ($1 maximum), at most $2 calls and approximately ${3}k tokens of evidence, using bounded search/line ranges, not whole large files.\n"},
	{regexp.MustCompile(`(?m)^- \*\*Delegated direct:\*\* .*\n`), ""},
	{regexp.MustCompile(`(?m)^Each trigger holds only when.*\n`), "Each trigger holds only when its condition truly holds, and only then is it required. When one fires, stop and delegate through the runtime's subagent mechanism before continuing. Delegation keeps the parent context thin enough to orchestrate; it does not slow the work down.\n\n"},
	{regexp.MustCompile(`(?m)^- \*\*Writer trigger:\*\*.*\n`), "- **Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer, whatever its size: one writer per unit of behavior, its code, tests, and docs together, never split across writers and never launched while a unit it depends on still runs. Independent units with disjoint edit surfaces launch together in one turn.\n"},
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

// fullDelegationApplies reports whether the variant renders: Claude only.
func fullDelegationApplies(agent model.AgentID, requested bool) bool {
	return requested && agent == model.AgentClaudeCode
}
