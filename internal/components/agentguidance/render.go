// Package agentguidance owns the always-installed orchestrator prompt: the
// rules and skills that tell a coordinator when a request may change files,
// who makes the change, and when the work is done. The prose is authored as
// embedded markdown, one file per installed artifact, under
// internal/assets/claude/orchestrator; this package only renders and delivers
// it.
package agentguidance

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// promptAssetDir holds rules/<rule>.md and skills/<skill>.md, each the complete
// installed file with placeholders, plus the transitional workspace/ pair.
const promptAssetDir = "claude/orchestrator/"

// ReviewContract is the runtime-bound native review execution contract, cut
// around its stop reason code block: the block fills one skill and the rest of
// the contract another. Every part is trimmed of surrounding blank lines.
type ReviewContract struct {
	BeforeStopCodes string
	StopCodes       string
	AfterStopCodes  string
}

// Whole returns the contract as one document.
func (c ReviewContract) Whole() string {
	return c.BeforeStopCodes + "\n\n" + c.StopCodes + "\n\n" + c.AfterStopCodes
}

// A behavior anchor is an HTML comment in the authored text, `<!-- b:R12 -->`,
// that marks where one numbered behavior of the prompt specs is stated. The
// behavior checklist test finds a behavior by its anchor instead of by its
// wording. Anchors never reach an installed file.
var behaviorAnchor = regexp.MustCompile(`<!-- b:[A-Za-z0-9.]+ -->`)

// promptRenderer substitutes the placeholders of one authored file. Included
// text is inserted as it is and never scanned for placeholders of its own.
type promptRenderer struct {
	values      *strings.Replacer
	keepAnchors bool
}

// newPromptRenderer resolves every value an authored file may ask for: the
// runtime identity, the budget numbers of the capability manifest, and three
// includes (the review contract, its stop reason codes, and the resolved
// worker assignments table).
func newPromptRenderer(agent model.AgentID, options RoutingOptions) (promptRenderer, error) {
	manifest, err := capabilitymanifest.ForAgent(agent)
	if err != nil {
		return promptRenderer{}, fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}
	if agent != model.AgentClaudeCode {
		return promptRenderer{}, fmt.Errorf("render orchestrator for %q: runtime has no orchestrator", agent)
	}
	contract, err := reviewExecutionContract(agent, options.ReviewContract)
	if err != nil {
		return promptRenderer{}, fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}
	inline, delegated := manifest.ImplementationRouting.DirectInline, manifest.ImplementationRouting.DelegatedDirect
	number := func(value uint32) string { return strconv.FormatUint(uint64(value), 10) }
	return promptRenderer{values: strings.NewReplacer(
		"{{LSH_RUNTIME_AGENT_ID}}", string(agent),
		"{{LSH_MAX_EVIDENCE_BATCHES}}", number(uint32(inline.MaxEvidenceBatches)),
		"{{LSH_MAX_EVIDENCE_CALLS}}", number(uint32(inline.MaxEvidenceCalls)),
		"{{LSH_EVIDENCE_KTOKENS}}", number(inline.ApproxEvidenceTokens/1000),
		"{{LSH_SEQUENTIAL_LOOKUPS}}", number(uint32(delegated.ApproxSequentialLookupLimit)),
		"{{LSH_HANDOFF_KTOKENS}}", number(delegated.ApproxHandoffTokens/1000),
		"{{LSH_MAX_PARENT_SPOT_CHECKS}}", number(uint32(delegated.MaxParentSpotChecks)),
		"{{LSH_PARENT_CONTEXT_KTOKENS}}", number(delegated.ApproxParentContextTokens/1000),
		"{{LSH_REVIEW_CONTRACT_BEFORE_STOP_CODES}}", contract.BeforeStopCodes,
		"{{LSH_REVIEW_STOP_CODES}}", contract.StopCodes,
		"{{LSH_REVIEW_CONTRACT_AFTER_STOP_CODES}}", contract.AfterStopCodes,
		"{{LSH_WORKER_ASSIGNMENTS}}", strings.TrimRight(model.RenderClaudeODDAssignments(options.ClaudeModelAssignments, options.ClaudePhaseAssignments), "\n"),
	)}, nil
}

// render returns one authored file with its placeholders resolved. A
// placeholder nothing resolves fails the render instead of reaching a prompt.
func (r promptRenderer) render(name string) (string, error) {
	content, err := assets.Read(promptAssetDir + name)
	if err != nil {
		return "", fmt.Errorf("render orchestrator asset %s: %w", name, err)
	}
	if !r.keepAnchors {
		content = behaviorAnchor.ReplaceAllString(content, "")
	}
	content = r.values.Replace(content)
	if strings.Contains(content, "{{LSH_") {
		return "", fmt.Errorf("render orchestrator asset %s: unresolved template placeholder", name)
	}
	return content, nil
}

var skillFrontmatter = regexp.MustCompile(`(?s)\A---\nname: ([^\n]+)\ndescription: ("[^\n]*")\n---\n\n(.*)\z`)

// skillBody returns the body of a rendered skill file after checking what
// Claude Code requires of it: its own name, a description and a body, both
// within their budgets.
func skillBody(name, content string) (string, error) {
	match := skillFrontmatter.FindStringSubmatch(content)
	if match == nil || match[1] != name {
		return "", fmt.Errorf("orchestrator skill %q has no name and description frontmatter of its own", name)
	}
	description, err := strconv.Unquote(match[2])
	if err != nil || strings.TrimSpace(description) == "" || len(description) > maxSkillDescriptionChars {
		return "", fmt.Errorf("orchestrator skill %q needs a quoted description of at most %d characters", name, maxSkillDescriptionChars)
	}
	body := match[3]
	if strings.TrimSpace(body) == "" || len(body) > maxSkillBodyBytes {
		return "", fmt.Errorf("orchestrator skill %q body is %d bytes; it needs 1 to %d", name, len(body), maxSkillBodyBytes)
	}
	return body, nil
}

// renderPromptSections returns the two managed sections of the single-file
// delivery, which has no skills: the orchestrator section and the routing
// section.
//
// Transitional: while workspace/orchestrator.md and workspace/routing.md exist
// they are the two sections, byte for byte what was installed before the prose
// moved into per-file assets. Once they are deleted the sections are the rules
// with the skill bodies appended (see joinPromptSections).
func renderPromptSections(agent model.AgentID, options RoutingOptions) (orchestrator, routing string, err error) {
	renderer, err := newPromptRenderer(agent, options)
	if err != nil {
		return "", "", err
	}
	if _, statErr := fs.Stat(assets.FS, promptAssetDir+"workspace/orchestrator.md"); errors.Is(statErr, fs.ErrNotExist) {
		files, err := buildClaudeGlobalFiles(renderer)
		if err != nil {
			return "", "", err
		}
		return joinPromptSections(files)
	}
	if orchestrator, err = renderer.render("workspace/orchestrator.md"); err != nil {
		return "", "", err
	}
	routing, err = renderer.render("workspace/routing.md")
	return orchestrator, routing, err
}

// joinPromptSections builds the single-file sections from the rules and
// skills: each authored rule is followed by the body of every skill it names,
// under a `### <skill-name>` heading, in the order it names them. A skill both
// rules name goes with the first; a skill no rule names is an error.
func joinPromptSections(files claudeGlobalFiles) (orchestrator, routing string, err error) {
	placed := map[string]bool{}
	section := func(rule claudeGlobalFile) (string, error) {
		var out strings.Builder
		out.WriteString(rule.content)
		for remaining := rule.content; ; {
			next, at := claudeGlobalFile{}, -1
			for _, skill := range files.skills {
				if i := strings.Index(remaining, "`"+skill.name+"`"); !placed[skill.name] && i >= 0 && (at < 0 || i < at) {
					next, at = skill, i
				}
			}
			if at < 0 {
				return out.String(), nil
			}
			body, err := skillBody(next.name, next.content)
			if err != nil {
				return "", err
			}
			placed[next.name] = true
			remaining = remaining[at:]
			out.WriteString("\n### " + next.name + "\n\n" + body)
		}
	}
	if orchestrator, err = section(files.rules[0]); err != nil {
		return "", "", err
	}
	if routing, err = section(files.rules[1]); err != nil {
		return "", "", err
	}
	for _, skill := range files.skills {
		if !placed[skill.name] {
			return "", "", fmt.Errorf("orchestrator skill %q is named by no rule", skill.name)
		}
	}
	return orchestrator, routing, nil
}
