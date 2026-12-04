# Effective prompting for Claude: sourced research report

Purpose: input to the leash prompt style guide (`docs/research/prompt-style-guide.md`, task T3 of `lsh/tasks/prompt-rewrite.md`). It collects what Anthropic recommends and what practitioners and researchers report, so each style rule can cite a finding here.

How to read it:

- Part 1 is Anthropic official guidance. Part 2 is community and expert guidance. They are kept apart on purpose. Part 3 compares them. Part 4 is interpretation for leash, not source text.
- Every recommendation is followed by its source URL(s). Short quotes are verbatim from the sources as the researchers recorded them.
- Evidence labels in Part 2: **[measured]** benchmark or controlled test, **[small-n]** a test with a small sample, **[anecdotal]** practitioner experience. Model-version notes (for example "measured on Fable 5.2") are kept because guidance is often specific to a model.
- Finding IDs: Part 1 uses A1..I2 and Part 2 uses 1..36, as in the two raw research outputs, so later documents can cite them.

## Key conclusions

1. Plain wording beats emphasis. On current Claude models, ALL-CAPS, "IMPORTANT" and "MUST" mostly make Claude over-apply a rule (A3). A rule with no exceptions belongs in a hook or deny rule, not in prompt text (C5).
2. Write down only what Claude cannot find by reading the repo (C1).
3. Give the reason behind an absolute rule and say where it applies. Current models take "never" literally (A2, A4, A5).
4. Delete instructions written for older models: standing orders to delegate, to verify or double-check, to keep going, and to think harder (E1, E2, F5).
5. Load only what is needed. Keep always-loaded files short and put procedures in skills that load on demand (C3, C4, G2). Community measurements agree: compliance drops as instruction count and context length grow (findings 1, 2, 14).
6. Prompt text is a request, a hook is a guarantee (C5, finding 25).
7. Where Anthropic and practitioners disagree (capitals, specialist subagents, prompt size), Part 3 gives the reconciliation. Part 1 wins where the community's from-memory notes conflict with it.
8. Test prompt changes against observed failures, not imagined ones (I2, findings 23, 24).

## Load caveats

Official research (Part 1):

- Every page loaded. The two docs.claude.com URLs redirected to platform.claude.com.
- The sub-agents and skills pages were too long for one fetch and were read in two parts; a small middle part of sub-agents ("Manage subagent context") may be incomplete.
- Sources 2-7, 19-24 and parts of 18 (numbering in the Part 1 source list) came through a summarizing fetch tool, so quotes from them are close but not guaranteed exact. Quotes from 1, 9, 12, 15, 16 and 17 come from raw page text.
- Not separately fetched: the hooks guide, slash-commands, the standalone extended-thinking and prompt-template pages, and Sonnet 5, Fable 5 and Fable 5.1 model pages. Haiku 5.5 is the only small-model page read.

Community research (Part 2):

- About 40 sources were fetched; the Hamel Husain and Shreya Shankar FAQ was read only in its first ~100k of 156k characters; the 12-factor-agents page gave factor titles only.
- Some pages were seen only in search snippets and are not relied on (listed under the community sources).
- The "Compared with Anthropic" lines in Part 2 were written from memory of Anthropic's guidance, before the official research was complete. They are superseded by Part 1 wherever they conflict.

---

# Part 1. Official Anthropic guidance

Source: the official research output (24 sources, listed at the end). Where a finding was measured on one model, it says so.

## A. Instruction style and wording

**A1. Be clear, direct and specific.** Claude is a "brilliant but new employee who lacks context on your norms and workflows." The test: "Show your prompt to a colleague with minimal context on the task and ask them to follow it. If they'd be confused, Claude will be too." Use numbered steps when order or completeness matters.
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**A2. Explain why a rule exists.** "NEVER use ellipses" is the weaker form. The stronger form names the reason: the text goes to a text-to-speech engine that cannot pronounce ellipses. "Claude can generalize from the explanation." The Nov 2025 blog post makes the same point with a bare "NEVER use bullet points."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://claude.com/blog/best-practices-for-prompt-engineering

**A3. Emphasis and aggressive wording now cause over-triggering.** The most important finding for the rewrite.

- Prompting best practices: Opus 4.5 and 4.6 "are also more responsive to the system prompt than previous models. If your prompts were designed to reduce undertriggering on tools or skills, these models might now overtrigger. The fix is to soften any aggressive language. Where you might have said 'CRITICAL: You MUST use this tool when...,' you can use more normal prompting such as 'Use this tool when...'" Lines like "If in doubt, use [tool]" also cause over-triggering (measured on Opus 4.6).
- Claude Code best practices, under "What you can stop doing": "Add IMPORTANT or ALL CAPS to instructions Claude keeps missing — Older models sometimes needed the emphasis. Current ones follow a plainly worded line, and piling on emphasis mostly makes Claude over-apply the rule. If it's a rule that can't bend, turn it into a hook or a deny rule. If the line is getting lost in a long file, the file needs to be shorter."
- Same page: "If Claude keeps ignoring a line that *is* in CLAUDE.md, adding IMPORTANT probably won't fix it."
- Same page: "If you keep adding emphasis to a CLAUDE.md line and Claude still misses it, that's a sign the line belongs in a hook."

Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://code.claude.com/docs/en/best-practices

**A4. "Never" is read as absolute, so give scope and an exception path.** Measured on Fable 5.2: "The model treats an instruction that contains 'never' as absolute. For example, write 'ask for approval before deleting files' instead of 'never delete files'." Before migrating, "delete cautions whose reason no longer holds, and rewrite absolute rules with their scope and reason."
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

**A5. Current models follow instructions literally, so state the scope.** Measured on Opus 4.8; the overview table also lists "literal instruction following" for Sonnet 5. Opus 4.8 "does not silently generalize an instruction from one item to another, and it does not infer requests you didn't make. … state the scope explicitly." A related harness effect: review prompts that say "only report high-severity issues" or "be conservative" lower recall, because the model drops findings below that bar. Opus 5 shows the same. Ask for coverage and filter in a separate step.
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-4-8 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5

**A6. Say what to do, not what to avoid.** "Instead of: 'Do not use markdown in your response' Try: 'Your response should be composed of smoothly flowing prose paragraphs.'" Opus 5 and 4.8 add: "Positive examples of the communication style you want tend to be more effective than instructions about what not to do."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5

**A7. Aim for the "right altitude".** Avoid both "hardcoding complex, brittle logic" and "vague, high-level guidance." Use the "minimal set of information that fully outlines your expected behavior"; minimal does not have to mean short. Start minimal on the best model and add instructions only for failures you observe.
Source: https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents

**A8. Prefer heuristics to rigid rules.** From the multi-agent research post (Jun 13, 2025): "instilling good heuristics rather than rigid rules." Claude Code best practices agrees: "Most of the time, you want Claude to decide. Almost every guideline has exceptions … Claude is usually better placed to make that call than a rule you wrote in advance."
Sources: https://www.anthropic.com/engineering/multi-agent-research-system ; https://code.claude.com/docs/en/best-practices

**A9. Match degrees of freedom to how fragile the task is.** Give high freedom (plain text) where several approaches are valid. Give low freedom ("Run exactly this script … Do not modify the command") where operations are fragile or "a specific sequence must be followed." The page's analogy: a narrow bridge with cliffs versus an open field.
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

**A10. Write style rules with care; hard writing limits backfire.** Measured on Fable 5.2: "a hard limit such as 'one instruction per sentence, in 20 words or fewer' can make its prose choppy."
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

**A11. Roles are cheap and useful, but use them sparingly.** The docs say "Even a single sentence makes a difference." The Nov 2025 blog calls heavy role prompting and heavy XML "outdated techniques" and says to state the perspective you want instead. Fable 5.2 responds strongly to framing about who owns the code: "You are the owner and long-term maintainer of this codebase" led to code being consolidated in about 75% of runs versus under 10% without it, at +70-80% tokens and with changes nobody asked for. A scope limit does not cancel that sentence.
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://claude.com/blog/best-practices-for-prompt-engineering ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

## B. Structure and format

**B1. Section the prompt with XML tags or Markdown headers.** Separate background, instructions, tool guidance and output format. "Use consistent, descriptive tag names across your prompts," and nest tags where the content has a hierarchy. The Nov 2025 blog says XML is now optional: "Clear headings, whitespace, and explicit wording often suffice."
Sources: https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://claude.com/blog/best-practices-for-prompt-engineering

**B2. CLAUDE.md structure.** "Group related instructions under markdown headers and bullets. Organized sections are easier for Claude to follow than dense paragraphs."
Source: https://code.claude.com/docs/en/memory

**B3. The prompt's style shapes the output's style.** "Removing markdown from your prompt can reduce the volume of markdown in the output."
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**B4. Put long data first and the query last.** For inputs over 20k tokens, a query at the end "can improve response quality by up to 30 percent." For long documents, ask for quotes before the analysis.
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**B5. In a long prompt, repeat key preferences near the end.** For Opus 5: "In a long system prompt, pair the instruction with a short reminder near the end of the prompt."
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5

**B6. Contradictions are silently resolved one way or the other.** "If two instructions contradict each other, Claude may pick one arbitrarily." Review CLAUDE.md files, nested files and rules periodically. `/doctor prompt-audit` flags "instructions written for older models, references to files or commands that don't exist, and files that contradict each other." Its default scope includes rules, skills, commands, subagents and output styles.
Source: https://code.claude.com/docs/en/memory

**B7. Use one term per concept throughout.** "Choose one term and use it throughout … Consistency helps Claude parse and follow instructions."
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

## C. Context budget and what goes where

**C1. Only write down what Claude cannot find itself.** "Only write down what Claude can't find by reading the repo, or what it would otherwise spend time rediscovering every session." Test each line: "Could it find this by reading the code? Would it actually go and look? If both are yes, leave it out." The same rule "applies to skills too."
Source: https://code.claude.com/docs/en/best-practices

**C2. "Claude is already very smart."** Ask of each piece: "Does Claude really need this explanation? … Does this paragraph justify its token cost?" The page's example: about 50 tokens of instruction beats about 150 tokens of explanation.
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

**C3. Always-loaded text costs attention on every task.** "Every line in it takes a little of Claude's attention on *every* task, whether it's relevant or not." Target under 200 lines per CLAUDE.md file, because "longer files consume more context and reduce adherence." `@imports` help organization but do not reduce cost. Claude Code warns at startup when combined instruction files pass a limit.
Sources: https://code.claude.com/docs/en/best-practices ; https://code.claude.com/docs/en/memory

**C4. Each kind of content has a home.**

| Content | Where it goes | Why |
|---|---|---|
| Facts and "always do X" rules | CLAUDE.md | Loaded every session |
| Rules that matter in part of the codebase | `.claude/rules/` with `paths:` | Loads only when matching files are opened |
| Procedures and reference material | Skills | Description always loaded; body only when used |
| Response voice, length or role | Output styles | Applies to every response in a session |
| Guarantees ("must hold every time") | Hooks, deny rules, managed settings | Enforced by the harness, not the model |
| Isolated or parallel work | Subagents | Separate context; only a summary returns |

"If an entry is a multi-step procedure or only matters for one part of the codebase, move it to a skill or a path-scoped rule."
Sources: https://code.claude.com/docs/en/features-overview ; https://code.claude.com/docs/en/memory ; https://claude.com/blog/steering-claude-code-skills-hooks-rules-subagents-and-more

**C5. Prompt text is a request; a hook is a guarantee.** "No matter how strongly you word it, whether Claude follows that line on a given turn is still Claude's call." "An instruction like 'never edit .env' in CLAUDE.md or a skill is a request, not a guarantee." The reverse also holds: "if you have hooks for things that are only preferences, delete them and let Claude decide."
Sources: https://code.claude.com/docs/en/best-practices ; https://code.claude.com/docs/en/features-overview

**C6. How CLAUDE.md is delivered.** It arrives "as a user message after the system prompt, not as part of the system prompt itself." Files are concatenated, with the most specific read last. Block-level HTML comments are stripped, so maintainer notes cost no tokens. The project-root CLAUDE.md is re-injected after `/compact`. Nested files and path-scoped rules over a per-file size limit are cut off (40k characters at a 200K window).
Source: https://code.claude.com/docs/en/memory

**C7. Rules files.** "Each file should cover one topic." `paths` is the only frontmatter field read. Rules without `paths` load at launch with the same priority as `.claude/CLAUDE.md`. The Steering blog post (Jun 18, 2026) adds: give CLAUDE.md an owner, review changes to it like code, and treat it as an index that points to other files.
Sources: https://code.claude.com/docs/en/memory ; https://claude.com/blog/steering-claude-code-skills-hooks-rules-subagents-and-more

**C8. Context engineering in general.** Keep "lightweight identifiers" such as paths and links, and retrieve content just in time. Subagents should return condensed summaries, "often 1,000-2,000 tokens." "Do the simplest thing that works."
Source: https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents

## D. Examples

**D1. Examples steer format reliably.** "Examples are one of the most reliable ways to steer Claude's output format, tone, and structure." Make them relevant, diverse and structured (wrapped in `<example>` / `<examples>`), and "include 3-5 examples for best results."
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**D2. Use a few canonical examples, not a long list of edge cases.** Use "diverse, canonical examples" rather than a laundry list of edge-case rules.
Source: https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents

**D3. Claude 4.x copies examples closely.** Examples "should model only the behavior you want." Start with one and add more only if needed.
Source: https://claude.com/blog/best-practices-for-prompt-engineering

**D4. Skills checklist: "Examples are concrete, not abstract."** Input/output pairs "convey the desired style and level of detail … more clearly than descriptions alone."
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

## E. Agent behavior on current models (remove old scaffolding)

**E1. Remove "keep going / don't be lazy / think harder" lines.** From "What you can stop doing": "Current models usually carry on through an agreed task without being told, and lines like that are more likely to cause over-work than fix a stall. Giving Claude a check to pass is different, and still worth doing." "think hard" and "be thorough" are "ordinary prompt text," and effort is the real control. "be ambitious" still helps when you want a larger scope. The general page agrees: "Tune anti-laziness prompting … Claude 4.6 models are more proactive and might overtrigger."
Sources: https://code.claude.com/docs/en/best-practices ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**E2. Remove explicit verification and double-check instructions.** Measured on Opus 5: "If your prompt contains explicit verification instructions ('include a final verification step for any non-trivial task,' 'use a subagent to verify'), remove them: instructions like these cause over-verification." Likewise, avoid "double-check your answer." Exception for low effort on smaller models: Haiku 5.5 and Sonnet 5.5 at `low` sometimes skip checks. For that case Anthropic gives a "run a real check that exercises the change" paragraph, quoted on both model pages. The general method is to give a pass/fail check, not to order a review.
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-haiku-5-5 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5-5

**E3. Give the agent a check to run and ask for evidence.** "Give Claude something it can run that comes back pass or fail." "Ask Claude for *evidence*: the command it ran and its output." Reviewers should be told to "skip style," because "a reviewer that's asked to find problems will always find *something*."
Source: https://code.claude.com/docs/en/best-practices

**E4. Control scope.** Opus 4.5 and 4.6 tend to overengineer. The canonical counter-prompt is "Avoid over-engineering. Only make changes that are directly requested or clearly necessary," followed by Scope, Documentation, Defensive coding and Abstractions bullets. For Opus 5: "Deliver what was asked, at the scope intended. Make routine judgment calls yourself, and check in only when different readings of the request would lead to materially different work…"
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5

**E5. Act versus suggest.** Current models are "trained for precise instruction following." "Can you suggest some changes" gets suggestions only. Anthropic gives both a `<default_to_action>` block and a `<do_not_act_before_instructions>` block, depending on the posture you want.
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**E6. Reversibility and confirmation.** The sample prompt encourages "local, reversible actions" and asks before destructive, hard-to-reverse or externally visible ones. It also says "do not use destructive actions as a shortcut" (for example `--no-verify`).
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**E7. Caution piles up in memory and rule files.** Measured on Fable 5.2, seen mostly in multi-agent setups: "Cautious instructions can build up from past sessions through memory, notes, and instruction files." Remedies:

- Remove stale notes.
- "Name the steps that need no approval."
- Narrow stop conditions such as "stop and review at the first error."
- Be specific in approval rules. Listing "sending messages to people outside this conversation" among the steps that need approval made the model hold back about half of its routine requests.

Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

**E8. Finish the whole task, but name the stops you do want.** Measured on Fable 5.2 and Opus 5.5. Anthropic gives "Finishing work" text and an "unattended" paragraph that names four unwanted ways of ending a turn:

1. A summary that announces the next step but takes no action.
2. An offer to continue unless the user objects.
3. A list of decisions for the user when none of them blocks the work.
4. Stopping to report because a milestone is done.

The stops you do want are "where nothing can move without them." Both texts "do not override the need for confirmation on risky or destructive actions." Opus 5.5 "is responsive to instructions that name the specific kinds of early stop you want it to avoid."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5-5

**E9. Remove instructions that ask for reasoning in the response text.** Applies to Opus 5 and later, Sonnet 5.5, Haiku 5.5 and Fable 5.2. "Prompts, skills, and tool descriptions that ask Claude … to write its thinking or reasoning, verbatim or in a fixed format, might be declined with the `reasoning_extraction` refusal category." Ask for "a short explanation of the answer or a summary of the actions taken" instead. Also remove "don't think" rules, which increase leakage of internal tags. On Fable 5.2, Sonnet 5.5 and Haiku 5.5, "think less" lines do not work; lower the effort instead.
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

**E10. Progress updates and final reports.** If you want narration, describe the cadence: "Before your first tool call, say in one sentence what you're about to do. While working, give a brief update only when you find something important or change direction. When you finish, lead with the outcome…" (Opus 5). Fable 5.2 has a "Communicating clearly" block: "Write for an intelligent but low-context reader … do not use a term or abbreviation that you made up during the work … use a paragraph of flowing prose where ideas connect, and keep bullets for lists of separate items."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

**E11. Parallel tool calls and long-horizon state.** There is a canonical `<use_parallel_tool_calls>` block. (The researcher notes the current Claude Code harness already injects similar text.) For multi-window work, use structured state (`tests.json`), freeform progress notes and git. Tell the agent it will be compacted so it does not stop early.
Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**E12. Hallucination guards.** Use `<investigate_before_answering>` ("Never speculate about code you have not opened…"). Allow "I don't know." Ground claims in quotes and retract claims no quote supports.
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices ; https://platform.claude.com/docs/en/test-and-evaluate/strengthen-guardrails/reduce-hallucinations

## F. Subagent design (Claude Code)

**F1. File format and what a subagent sees.** The body becomes the system prompt. "Subagents receive this system prompt plus basic environment details like the working directory, not the Claude Code system prompt." A subagent does not see the conversation, skills already invoked or files already read. It gets the task message Claude writes, the full CLAUDE.md hierarchy (unless `omitClaudeMd`), git status, preloaded `skills:` content (full text) and a roster of sibling agents. It does not get auto memory. Output styles do not apply to non-fork subagents.
Source: https://code.claude.com/docs/en/sub-agents

**F2. Descriptions route the work, so keep them short and distinct.** "Claude uses each subagent's description to decide when to delegate." Write "descriptions that single out one subagent." There is a combined budget warning at 15,000 tokens: "move detail into each subagent's system prompt, which only loads when that subagent runs." "Use proactively" encourages delegation, so use it only where that is what you want (see F5).
Source: https://code.claude.com/docs/en/sub-agents

**F3. Design focused agents and enforce limits in config.** "Design focused subagents: each subagent should excel at one specific task." "Limit tool access." A `tools: Read, Grep, Glob` limit "is enforced by Claude Code rather than requested in a prompt." A Bash tool can still write files; use a `PreToolUse` hook for finer control. The docs' example prompts are short: a role sentence, "When invoked:" numbered steps, a checklist and an output shape.
Sources: https://code.claude.com/docs/en/sub-agents ; https://code.claude.com/docs/en/best-practices

**F4. A good delegation brief has four parts.** "Each subagent needs an objective, an output format, guidance on the tools and sources to use, and clear task boundaries." Vague briefs caused duplicated work. Write explicit rules for scaling effort to task complexity.
Source: https://www.anthropic.com/engineering/multi-agent-research-system

**F5. Current models over-delegate, and standing delegation lines make it worse.**

- Opus 4.6 has "a strong tendency to use subagents."
- Opus 5 "delegates to subagents more readily."
- Fable 5.2 reviews its own work with subagents at high effort.

Anthropic's damping prompt (Opus 5): "Delegate to a subagent only for large tasks that are genuinely independent and parallelizable … Do not delegate work you can finish yourself in a handful of tool calls, and do not use subagents to verify or double-check your own work." Fable 5.2: "If your system prompt, skills, or agent files tell the model to delegate, review those lines first." Claude Code best practices dropped two old pieces of advice: "Use subagents to protect your context window" and "Delegate to a subagent for a better answer." "A fresh reviewer does help … which is a different thing from delegating."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5 ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2 ; https://code.claude.com/docs/en/best-practices

**F6. Rules that must reach a subagent go in the brief.** The main thread "still has your full CLAUDE.md when it reads these subagents' results, so most rules don't need to reach the subagent itself." If a rule must reach it, "restate it in the prompt you give Claude when delegating."
Source: https://code.claude.com/docs/en/sub-agents

**F7. Smaller models running as subagents.** On Haiku 5.5, long agent prompts at `low` effort cause early stopping and skipped checks. Anthropic gives "Keep working until everything the user asked for is done…" text for this. Skills should be tested on Haiku, Sonnet and Opus: "What works perfectly for Opus might need more detail for Haiku."
Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-haiku-5-5 ; https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

## G. Skills authoring

**G1. The description is the trigger.** Say what the skill does and when to use it, in the third person. Good: "Processes Excel files…". Avoid: "I can help…" or "You can use this…". Include key terms users would say. Limits:

- API rules: `name` up to 64 characters, lowercase letters, numbers and hyphens, no "anthropic" or "claude"; `description` up to 1,024 characters.
- Claude Code: the listing truncates `description` + `when_to_use` at 1,536 characters, so "put the key use case first." The whole listing is budgeted at about 1% of the context window, and the least-used skills lose their descriptions first.
- Naming: gerund form is preferred; avoid vague names like `helper` or `utils`.

Sources: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices ; https://code.claude.com/docs/en/skills

**G2. Progressive disclosure.** Three levels:

| Level | When it loads | Token cost |
|---|---|---|
| Metadata | Always | About 100 tokens |
| Body | When triggered | Under 5k tokens |
| Bundled files | When read | None until accessed |

Keep the body under 500 lines. Keep references one level deep from SKILL.md, because Claude "might use commands such as `head -100`" on nested files. Put a table of contents at the top of reference files over 100 lines. Say whether a script is to be run or read as reference.
Sources: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview ; https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices ; https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills

**G3. Skills behave differently at runtime in Claude Code.**

- "The rendered SKILL.md content enters the conversation as a single message and stays there … Claude Code does not re-read the skill file … so write guidance that should apply throughout a task as standing instructions rather than one-time steps." For example, "Run the tests after every edit" instead of "Run the tests."
- After compaction, only the first 5,000 tokens of each skill are re-attached, within a 25k total, so "put the most important instructions near the top."
- "State what to do rather than narrating how or why." This is in some tension with A2: give a reason where it changes behavior, and cut narration that does not.
- `context: fork` only works with a real task, not with guidelines alone.
- Use `disable-model-invocation: true` for workflows with side effects; it also removes the description cost.

Sources: https://code.claude.com/docs/en/skills ; https://code.claude.com/docs/en/features-overview

**G4. Workflows, checklists and feedback loops.** Give a copyable checklist for complex flows. Use a loop of validate, fix, repeat, and "Only proceed when validation passes." Give a default with an escape hatch, not a menu of options. Avoid information that will go stale.
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

**G5. Build evaluations first and iterate with two Claudes.** "Create evaluations BEFORE writing extensive documentation." Use at least three scenarios and measure a baseline without the skill. "Claude A" writes the skill and "Claude B" tests it. Watch for unexpected exploration paths and ignored files. The Claude Code tool for this is `skill-creator` (A/B comparison, description tuning).
One tension, per the researcher: this page says Claude A "might recommend … stronger language such as 'MUST filter'." The researcher reads that as a description of what Claude A might suggest, not a recommendation. It conflicts with the newer guidance in A3, which is backed by measurements.
Sources: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices ; https://code.claude.com/docs/en/skills

**G6. Fully qualify MCP tool names** as `ServerName:tool_name`, and do not assume packages are installed.
Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices

## H. Output styles

**H1. A custom style removes Claude Code's built-in engineering instructions unless `keep-coding-instructions: true` is set.** Those instructions cover "how to scope changes, write comments, and verify work." Styles apply to the main thread and forks, not to other subagents. A style "doesn't guarantee that something always happens." Use output styles only for voice, length, format or a change of role, and put project facts in CLAUDE.md.
Source: https://code.claude.com/docs/en/output-styles

**H2. Use output styles sparingly.** The Steering blog says they "should be used judiciously" and carry the highest instruction-following weight of any method. Adherence to appended instructions weakens as more of them, especially contradictory ones, pile up.
Source: https://claude.com/blog/steering-claude-code-skills-hooks-rules-subagents-and-more

## I. Tools and process

**I1. Write tool definitions with the same care as prompts.**

- "Tool definitions and specifications should be given just as much prompt engineering attention as your overall prompts."
- Write them as "a great docstring for a junior developer," and design them so mistakes are hard to make ("poka-yoke").
- Use unambiguous parameter names and namespacing.
- Make errors "specific and actionable."
- "Even small refinements to tool descriptions can yield dramatic improvements."

Sources: https://www.anthropic.com/engineering/building-effective-agents ; https://www.anthropic.com/engineering/writing-tools-for-agents

**I2. Process.** Prompt engineering assumes success criteria, a way to test against them, and a draft. Start with about 20 realistic queries. "The Claude 4 models can be excellent prompt engineers," so let Claude improve the prompts. Fable 5.2's migration order:

1. Set effort.
2. Read every carried-over prompt, skill, agent file and memory file, and remove the patterns in E1, E2, E7 and E9.
3. Run long tasks and observe.
4. Add fixes one at a time and measure each.

Sources: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/overview ; https://www.anthropic.com/engineering/multi-agent-research-system ; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2

---

# Part 2. Community and expert guidance

Source: the community research output (30+ practitioner sources, 2023-2026, mostly 2025-2026). Evidence labels as in the purpose header. "Compared with Anthropic" lines are from the researcher's memory and are superseded by Part 1 where they conflict (see Part 3).

## A. Instruction density and length limits

**1. Every added instruction lowers compliance with all the others, and it gets worse past roughly 150 instructions.** [measured]

- Source: IFScale, Jaroslawicz et al., July 2025, https://arxiv.org/abs/2507.11538 (full text https://arxiv.org/html/2507.11538). It tested 20 models on up to 500 simple keyword-inclusion instructions.
- Best results at 500 instructions: gemini-2.5-pro 68.9%, o3 62.8%. Among Claude models, claude-3.7-sonnet 52.7%, claude-opus-4 with reasoning 52.1%, claude-sonnet-4 42.9%.
- Three ways models degrade:
  - Threshold: near-perfect until a "critical density", then it drops (reasoning models: gemini-2.5-pro, o3).
  - Linear: steady decline (gpt-4.1, claude-3.7-sonnet).
  - Exponential: falls fast, then levels off at about 7-15% (gpt-4o, llama-4-scout, claude-3.5-haiku).
- Failure type: at high density, models mostly leave instructions out rather than misapply them ("overwhelmingly err toward omission errors").
- Caveat: the task is keyword inclusion, not behavioral rules, so the exact numbers do not transfer to agent prompts. The direction does.
- Relevance: small or fast models (Haiku-class explorers, for example) degrade exponentially. Prompts for those workers should be much shorter than the orchestrator's.

**2. HumanLayer turns this into a budget for CLAUDE.md.** [anecdotal, citing IFScale]

- Source: HumanLayer, "Writing a good CLAUDE.md", https://www.humanlayer.dev/blog/writing-a-good-claude-md
- Quotes:
  - "Frontier thinking LLMs can follow ~ 150-200 instructions with reasonable consistency."
  - As instructions grow, the model "begins to **ignore all of them uniformly**."
  - "Claude Code's system prompt contains ~50 individual instructions." The post says that is already about a third of the budget before any user rules, skills or plugins load.
- Length: "general consensus is that < 300 lines is best, and shorter is even better." HumanLayer's own root file is under 60 lines.
- Implication: count instructions, not words. A configurator that installs about 48 files has to budget the instructions that load together in one session (rules plus orchestrator plus skill descriptions), not each file on its own.
- Compared with Anthropic: agrees with Anthropic's "keep CLAUDE.md concise" advice. Anthropic gives no number in the community researcher's recollection; the official page does give "under 200 lines" (Part 1, C3).

**3. Constraints held across a long task get dropped, especially ones meant for the end of a response.** [measured]

- Source: Mittal, "Did You Forget What I Asked? Prospective Memory Failures in LLMs", March/June 2026, https://arxiv.org/abs/2603.23530. Over 8,000 prompts, three model families, deterministic checkers.
- Compliance falls 2-21% when the model is also working on a demanding task.
- Constraints that apply at the end of the response ("terminal" constraints) fall by up to 50%. "Don't do X" constraints hold up comparatively well.
- Framing the instruction explicitly and adding a trailing reminder brought compliance back to 90-100% in many settings.
- Stacking constraints drops joint compliance sharply. Formatting constraints also hurt the main task: one model's GSM8K score fell from 93% to 27%.
- Implication: report-format rules for workers (for example "end with Risk: ...") are exactly this "terminal" type. Restate them at the end of the handoff and check them in code, not only in the prompt.

**4. Prompts accumulate rules. Prune them on a schedule.** [anecdotal]

- Eugene Yan, https://eugeneyan.com/writing/prompting/ (May 2024):
  - "Before we know it, our once-simple prompt has grown into a hundred lines."
  - Periodically "prune instructions that are no longer needed."
  - "Short, focused sentences separated by new lines tends to work best."
- Drew Breunig, https://www.dbreunig.com/2026/09/07/what-we-can-learn-from-claude-s-fable-5-1-system-prompt.html:
  - "many system instructions are targeted during training, rendering them moot."
  - He warns about "prompt debt" and getting "stuck on yesterday's models."
- nilenso / Breunig study, https://blog.nilenso.com/blog/2026/02/10/how-system-prompts-define-agent-behaviiour/: Claude Code's own prompt "bounces around a bit … the trend is a march upward."
- Relevance: a from-scratch rewrite is the moment to drop rules that only patched older models.

## B. Emphasis, capitals and forceful wording

**5. The evidence that capitals help is weak. Some vendors now warn that forceful wording backfires on newer models.** [mixed]

- Small test: Anand, https://www.s-anand.net/blog/shouting-at-llms/ (June 2025). All-caps gave about +2-3% compliance with 10 samples per model. His verdict: "The data is not too strong." [small-n]
- OpenAI GPT-4.1 guide, https://developers.openai.com/cookbook/examples/gpt4-1_prompting_guide:
  - All-caps and bribes are "generally unnecessary"; start without them.
  - They can make the model attend to an instruction too strictly.
  - "a single sentence firmly and unequivocally clarifying your desired behavior is almost always sufficient."
- OpenAI GPT-5 guide, https://developers.openai.com/cookbook/examples/gpt-5/gpt-5_prompting_guide: Cursor found "Be THOROUGH when gathering information" counterproductive. The model already gathers context proactively, and softer wording cut unnecessary tool calls. [anecdotal, vendor-reported]
- Gemini 3 (Phil Schmid), https://www.philschmid.de/gemini-3-prompt-practices: Gemini 3 "favors directness over persuasion."
- Compared with Anthropic: matches Anthropic's Claude 4.x guidance that aggressive "CRITICAL/MUST" wording can make newer models over-trigger and should be toned down (Part 1, A3). The community researcher's note that the Claude Code memory docs suggest "IMPORTANT"/"YOU MUST" to improve adherence was from memory and is superseded: the current Claude Code best-practices page, quoted in A3, says the opposite.

**6. Practitioners and production prompts still use capitals, sparingly, for known failure modes.** [anecdotal]

- MinusX's analysis of Claude Code's prompt (Aug 2025), https://minusx.ai/blog/decoding-claude-code/: IMPORTANT/NEVER/ALWAYS are "still state of the art" for steering away from failure modes.
- Geoffrey Huntley, https://ghuntley.com/ralph/: uses "SUPER IMPORTANT DO NOT IGNORE" and "DO NOT IMPLEMENT PLACEHOLDER OR SIMPLE IMPLEMENTATIONS." He compares them to playground signs that make the right action more likely.
- Jesse Vincent's superpowers, https://raw.githubusercontent.com/obra/superpowers/main/skills/using-superpowers/SKILL.md: wraps its key rule in `<EXTREMELY-IMPORTANT>` and writes "If you think there is even a 1% chance a skill might apply … you ABSOLUTELY MUST invoke the skill."
- Simon Willison on the Claude 4 system prompt, https://simonwillison.net/2025/May/25/claude-4-system-prompt/: capitals and repetition ("That's the third 'Claude is not a lawyer'") mark rules the model did not reliably follow.
- nilenso (same source as finding 4): Cursor's "DEFAULT TO PARALLEL" exists to counter a trained habit.
- Reconciling findings 5 and 6 (researcher's view): keep emphasis for a few observed, high-cost failures. When everything is shouted, nothing stands out, and on 4.x-class models broad emphasis risks over-triggering.

**7. Give the reason behind a rule and name its exceptions. Do not just add emphasis.** [anecdotal, with a vendor change as evidence]

- Breunig on the Fable 5.1 prompt (URL as in finding 4):
  - The old bullet rule failed because the prompt "specifically discouraged bullets, but never stated why."
  - Version 5.1 added the motivation and an explicit exception.
  - Numeric tool-call limits were replaced with a principle, "Use as many tool calls as needed to answer well, and no more," because the numbers were followed "too literally."
- Simon Willison (https://simonwillison.net/2025/May/25/claude-4-system-prompt/) draws the same lesson: formatting rules need to be stated explicitly, with their reasons.
- Compared with Anthropic: agrees closely ("add context/motivation", "explain why"; Part 1, A2).

**8. Pair every prohibition with something to do instead.** [anecdotal]

- Shrivu Shankar, "How I Use Every Claude Code Feature", https://blog.sshh.io/p/how-i-use-every-claude-code-feature: negative-only rules leave the agent stuck, so pair each "never" with a positive alternative.
- GPT-4.1 guide (URL as in finding 5): forcing tool use ("you must call a tool") produced made-up or empty inputs. Adding an escape ("if you don't have enough information to call the tool, ask the user") fixed it.
- Compared with Anthropic: agrees ("tell Claude what to do instead of what not to do"; Part 1, A6). Note one nuance from finding 3: "don't do X" constraints held up comparatively well in the prospective-memory study.

## C. Structure and placement

**9. Position matters: the start and end of a prompt get the most attention, and earlier instructions win at moderate density.** [measured]

- Lost in the Middle, Liu et al., 2023, https://arxiv.org/abs/2307.03172: accuracy is U-shaped, highest when the relevant information is at the start or end.
- IFScale (finding 1): a primacy bias peaks at about 150-200 instructions. Putting important instructions first helps at moderate density but is "a less effective strategy once extreme densities are reached."
- HumanLayer (finding 2): "LLMs bias towards instructions that are on the peripheries of the prompt."
- GPT-4.1 guide (URL as in finding 5): put instructions at both the beginning and end of long context; if only once, above the context is better. When instructions conflict, the one nearer the end tends to win.
- Gemini 3 (Schmid, URL as in finding 5): put role and constraints at the top, and task-specific instructions after the data.
- Caveat: Chroma found needle position had no notable effect in its retrieval task (finding 14).
- Relevance: put each file's one or two most important rules first, and restate the critical ones at the end of long skills and handoffs.

**10. Use consistent sections and delimiters. For Claude, XML tags work well.** [anecdotal plus vendor reports]

- Eugene Yan (URL as in finding 4): "For Claude, XML tags work particularly well."
- GPT-4.1 guide: start with markdown; XML is also good; for large document sets "JSON performed particularly poorly."
- GPT-5 guide (Cursor): structured XML-style sections improved adherence and let sections refer to each other.
- Schmid: "Don't mix XML or Markdown, choose one format for consistency."
- MinusX (URL as in finding 6): Claude Code uses markdown headings for sections and XML for `<system-reminder>` and `<good-example>`/`<bad-example>`.
- Compared with Anthropic: agrees (XML tags recommended; Part 1, B1 notes the Nov 2025 blog now calls them optional).

**11. Give the main decision as an explicit procedure, not a pile of dos and don'ts.** [anecdotal]

- MinusX: write out the algorithm for the most important task, ideally as a flowchart with examples. A long mixed list of Dos and Don'ts "tends to conflict and makes the model fragile."
- Jesse Vincent's writing-skills, https://raw.githubusercontent.com/obra/superpowers-skills/35c29f0fe22881149a991eca1276c148567a7c29/skills/meta/writing-skills/SKILL.md: use flowcharts only for non-obvious decision points, loops where the agent might stop early, and A-vs-B choices. Never use them for reference material or linear steps.

**12. Contradictions cost more than length, especially for reasoning models.** [anecdotal, vendor-reported]

- GPT-5 guide (URL as in finding 5): "poorly-constructed prompts containing contradictory or vague instructions can be more damaging to GPT-5." Its example pairs "never schedule without consent" with an auto-assign rule; reviewing for conflicts improved performance.
- MinusX: mixed do/don't lists "conflict."
- Relevance: in a 48-file system the main risk is rules in different files contradicting each other (orchestrator vs. rules vs. skill). Cross-file conflict review should be a required rewrite step. (Official support: Part 1, B6.)

## D. Examples

**13. Examples steer strongly. Use one good, canonical example, and watch for copying.** [anecdotal]

- Simon Willison: "use examples" is "the number one prompt engineering tip." (Source page as cited by the researcher among the Willison URLs, e.g. https://simonwillison.net/2025/Oct/16/claude-skills/ and https://simonwillison.net/2025/May/25/claude-4-system-prompt/; the raw output does not pin the quote to one page.)
- Jesse Vincent (writing-skills, URL as in finding 11): "One excellent example beats many mediocre ones." Avoid versions in several languages and narrow, story-like examples.
- Eugene Yan (URL as in finding 4): for classification-style tasks he uses "at least a dozen" diverse examples matched to the real input distribution, and about 5 for format-only goals. These are output-generation prompts, not agent rules.
- GPT-4.1 guide (URL as in finding 5): sample phrases get repeated word for word, so tell the model to vary them. Make sure the rules cover every behavior an example shows.
- Manus, Yichao Ji, July 2025, https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus: "don't few-shot yourself into a rut." Models imitate repeated patterns in their context.
- Compared with Anthropic: agrees ("canonical examples, not a laundry list of edge cases"; examples must match the desired behavior; Part 1, D2, D3). Anthropic's "3-5 examples" (D1) is in line with Yan's format-only figure.

## E. Context rot and budget

**14. Longer inputs make models worse, even on easy tasks.** [measured]

- Chroma, "Context Rot", July 14, 2025, 18 models, https://www.trychroma.com/research/context-rot:
  - Performance "varies significantly as input length changes, even on simple tasks."
  - Even one topically related distractor lowers accuracy, and the effect grows with length.
  - Coherent haystacks hurt more than shuffled ones.
  - "Claude Sonnet 4 and Opus 4 are particularly conservative and tend to abstain when uncertain."
  - "what matters more is how that information is presented."
- Databricks study, via Breunig (https://www.dbreunig.com/2025/06/22/how-contexts-fail-and-how-to-fix-them.html): correctness fell around 32k tokens for Llama 3.1 405B, earlier for smaller models.
- Relevance: near-relevant guidance (rules for other workflows loaded into every session) is exactly the distractor type that hurts most.

**15. Four ways context fails, with tool count as a concrete limit.** [some measured, some anecdotal]

- Source: Drew Breunig, https://www.dbreunig.com/2025/06/22/how-contexts-fail-and-how-to-fix-them.html. The four modes are poisoning, distraction, confusion and clash.
- Confusion: Berkeley's function-calling leaderboard found "every model performs worse when provided with more than one tool." Llama 3.1 8B failed with 46 tools and passed with 19.
- Clash: splitting a prompt across turns dropped performance 39% on average; o3 fell from 98.1 to 64.1 (arXiv 2505.06120, as cited by Breunig; the paper itself was not fetched).
- Fixes (https://www.dbreunig.com/2025/06/26/how-to-fix-your-context.html):
  - Choosing tools by retrieval gave up to 3x better tool selection.
  - Above 30 tools, "descriptions … begin to overlap, creating confusion."
  - The other fixes he names: quarantine, pruning, summarization, offloading.
- Relevance: skill descriptions and MCP tool descriptions behave like tool lists. Overlapping descriptions cause wrong picks or no pick.

**16. Bad context ranks as incorrect, then missing, then noisy. Aim for 40-60% of the window.** [anecdotal]

- Source: Dex Horthy, HumanLayer, https://github.com/humanlayer/advanced-context-engineering-for-coding-agents/blob/main/ace-fca.md
- "the worst things that can happen to your context window, in order, are:" incorrect information, then missing information, then too much noise.
- Keep "utilization in the 40%-60% range."
- Use "frequent intentional compaction" through a research, plan, implement sequence.
- A wrong research line can "land you with thousands of bad lines of code."
- Review research and plans for "more leverage than … the code."
- HumanLayer's CLAUDE.md post (finding 2) adds that errors compound: a bad research line leads to a bad plan, which leads to bad code.

**17. Define "context engineering" and keep stable content stable.** [anecdotal]

- Karpathy (via Simon Willison, https://simonwillison.net/2025/Jun/27/context-engineering/; tweet https://twitter.com/karpathy/status/1937902205765607626): "the delicate art and science of filling the context window with just the right information for the next step."
- Tobi Lütke (as quoted in the same Willison post): "providing all the context for the task to be plausibly solvable by the LLM."
- Phil Schmid, https://www.philschmid.de/context-engineering: "Most agent failures are not model failures," they are "context failures."
- Manus (URL as in finding 13):
  - KV-cache hit rate is "the single most important metric." Keep the prompt prefix stable (no timestamps at the top).
  - Hide tools rather than removing them mid-run.
  - Use the file system as context.
  - Recite goals by rewriting a todo list so they stay at the end of the context.
  - "leave the wrong turns in the context."
- Lance Martin, https://rlancemartin.github.io/2025/06/23/context_engineering/: four strategies, write, select, compress, isolate.
- Compared with Anthropic: agrees with Anthropic's "smallest set of high-signal tokens" framing (Part 1, A7, C8).

## F. Progressive disclosure (skills, CLAUDE.md, docs)

**18. Keep always-loaded files to universally relevant content and use pointers for the rest.** [anecdotal]

- HumanLayer (URL as in finding 2):
  - Put the why, what and how of the project (including how to verify) in CLAUDE.md.
  - Move task-specific docs to `agent_docs/*.md`, listed with one-line descriptions.
  - "Prefer pointers to copies." Use `file:line` instead of snippets that go stale.
  - Claude Code wraps CLAUDE.md with "this context may or may not be relevant", so content that is not universally relevant gets ignored.
- Shrivu Shankar (URL as in finding 8): do not `@`-include docs (they bloat every run), but a bare path often gets ignored. "Pitch" the agent on when and why to read a file.
- Jesse Vincent (URL as in finding 11): avoid `@` links that "force-load files immediately."
- Compared with Anthropic: agrees (progressive disclosure, one level of reference depth; Part 1, G2).

**19. Skills are cheap until triggered. Treat the description as the trigger and write it with search terms.** [anecdotal]

- Simon Willison, https://simonwillison.net/2025/Oct/16/claude-skills/:
  - Each skill "only takes up a few dozen extra tokens" until it loads.
  - "Skills are conceptually extremely simple."
  - "The simplicity is the point."
  - Many skills can be a single markdown file, with scripts only where they add reliability.
- Jesse Vincent's writing-skills (URL as in finding 11):
  - Put "SYMPTOMS not just abstract use cases" in the description, plus error messages, synonyms and tool names a future agent would search for.
  - Use verb-first names.
  - Word targets: under 150 words for getting-started workflows, under 200 for frequently loaded skills, under 500 for others.
- Compared with Anthropic: Anthropic recommends a third-person description of what the skill does and when to use it, and a SKILL.md body under 500 lines (Part 1, G1, G2). Vincent's word targets are far stricter. Note the naming difference too: Anthropic prefers gerund names, Vincent verb-first.

**20. Skills often do not trigger. Forcing an explicit check helps a lot.** [small-n]

- Scott Spence, Feb 2026, https://scottspence.com/posts/measuring-claude-code-skill-activation-with-sandboxed-evals. Sandboxed `claude -p` runs, Sonnet 4.5, 22 prompts run twice:
  - No hook: about 50-55% activation.
  - "Forced-eval" hook, where Claude writes YES/NO for each skill before acting: 100%.
  - On 24 harder prompts, forced-eval 75% with no false positives; the LLM pre-classifier 67% with 4 false positives.
  - Activation failed on generic phrasing. Distinctive keywords worked: "It just sometimes doesn't think to check."
- An earlier test on Haiku 4.5 had a near-zero baseline.
- One community report says some hooks lowered activation by about 30 points (https://deepwiki.com/spences10/claude-skills-cli/7.2-hook-types-and-success-rates). Not verified (seen only in a search snippet).
- Jesse Vincent's answer is a mandatory bootstrap prompt plus a rationalization table (finding 23).
- Relevance: an "on demand: when X, invoke skill Y" pointer scheme depends on activation. Make the trigger wording match the words that will actually appear in context, and test activation.

## G. Subagent handoffs and orchestration

**21. Context gets lost at handoffs. Share full context or keep writes single-threaded.** [anecdotal, from a production team]

- Cognition, "Don't Build Multi-Agents", Walden Yan, June 12, 2025, https://cognition.com/blog/dont-build-multi-agents:
  - "Share context, and share full agent traces, not just individual messages."
  - "Actions carry implicit decisions, and conflicting decisions carry bad results."
  - Flappy Bird example: two subagents given the same task built clashing parts (a Super Mario-style background and a bird that did not fit).
  - Start with "a single-threaded linear agent."
- Cognition follow-up, "Multi-Agents: What's Actually Working", Apr 22, 2026, https://cognition.com/blog/multi-agents-working:
  - What works: "multiple agents contribute intelligence to a task while writes stay single-threaded"; mostly "readonly" subagents.
  - Reviewers work best when "the coding and review agents do not share any context beforehand."
  - What fails: managers are "overly prescriptive"; agents assume they share state with children when they do not; children do not report upward by default.
- Compared with Anthropic: partly conflicts with Anthropic's multi-agent research system (parallel subagents, reported +90.2% on its internal eval; via Breunig's fixes post; the +90.2% figure is not in the official research output). They agree on read-only parallelism and a single synthesizer. See also Part 1, F4, F5.
- Relevance: a "parent owns git, bounded writers with disjoint edit surfaces, verifier gets no parent conclusion" design matches Cognition's 2026 findings: single writer per surface, clean-context reviewer. Handoffs should say explicitly what the child does not share.

**22. Subagents exist to protect the parent's context. Do not overspecialize them.** [anecdotal]

- Simon Willison, https://simonwillison.net/guides/agentic-engineering-patterns/subagents/:
  - "the main value of subagents is in preserving that valuable root context."
  - Warns against "dozens of different specialist subagents."
  - "Your root coding agent is perfectly capable of debugging or reviewing its own output."
  - Test runners should "report back with just details of any failures."
- Dex Horthy (URL as in finding 16): "Subagents are about context control."
- Huntley (URL as in finding 6): the main context acts as a scheduler; send expensive work out but limit parallelism ("only 1 subagent for build/tests").
- Shrivu Shankar (URL as in finding 8):
  - Custom subagents are "a brittle solution": they hide context from the main agent and impose a delegation workflow a human designed.
  - He prefers the "Master-Clone" pattern: Task-spawned copies of the main agent plus a strong CLAUDE.md.
- MinusX (URL as in finding 6): Claude Code allows one level of subagent branching, no recursion.
- Points of disagreement: Shrivu vs. specialist named agents. Simon allows specialist reviewer, test-runner and debugger agents. Weigh this when deciding how much behavior lives in named-agent prompts versus the handoff.
- Compared with Anthropic: agrees that subagents should return condensed results (Part 1, C8). Note that Part 1, F5 reports Claude Code best practices dropped "Use subagents to protect your context window" as standing advice, which differs from this finding's framing.

## H. Verifying prompts (evals for instructions)

**23. Test a skill or prompt before writing it: watch it fail without the prompt, then patch the observed rationalizations.** [anecdotal method, widely adopted]

- Jesse Vincent, https://blog.fsck.com/2025/10/09/superpowers/ and writing-skills (URL as in finding 11):
  - "NO SKILL WITHOUT A FAILING TEST FIRST."
  - The cycle: baseline without the skill (RED), minimal skill (GREEN), then add counters for each new rationalization (REFACTOR).
  - Easy quiz tests were useless. Pressure scenarios (outages, sunk cost, tempting shortcuts) exposed real failures.
  - "Violating the letter of the rules is violating the spirit of the rules."
  - Keep rationalization tables and red-flag lists.
- Persuasion research he draws on: Meincke, Shapiro, Duckworth, Mollick, Mollick, Cialdini, https://gail.wharton.upenn.edu/research-and-insights/call-me-a-jerk-persuading-ai/. GPT-4o-mini, 28,000 conversations: compliance went from 33% to 72% overall, and commitment from about 10-19% to 100%. [measured, but preliminary, on one older model, and about objectionable requests]
- Huntley (URL as in finding 6): tune by watching failures; "look at the prompt and instructions first" before blaming the tools.
- Compared with Anthropic: agrees with "build evaluations first" in Anthropic's skill guidance (Part 1, G5).

**24. Base prompt evals on error analysis of real traces, with binary checks, one judge per failure mode, and the judge validated against human labels.** [method from a recognized eval practice]

- Source: Hamel Husain and Shreya Shankar, https://hamel.dev/blog/posts/evals-faq/ (the page shows Sept 2026 dates; only the first ~100k of 156k characters were read).
- Error analysis is "the most important activity in evals"; review at least about 100 traces.
- "Write evaluators for errors you discover, not errors you imagine."
- Use pass/fail rather than Likert scales. Use code assertions for objective rules and LLM judges only for judgment calls.
- Validate judges with 100-200 labels per failure mode. Running many checks in one judge is "the most common mistake."
- Re-run error analysis after prompt or model changes.
- Shankar et al., "Who Validates the Validators?", https://arxiv.org/abs/2404.12272: "criteria drift"; grading outputs changes the criteria. [qualitative user study]
- Relevance: check the rewrite against transcripts of the current prompts' failures, not imagined ones. Rules like "end with a Risk line" can be checked mechanically.

**25. Deterministic tools beat instructions wherever possible.** [anecdotal]

- HumanLayer (URL as in finding 2): "Never send an LLM to do a linter's job"; use Stop hooks.
- Shrivu Shankar (URL as in finding 8):
  - Hooks are the "must-do" rules, CLAUDE.md the "should-do."
  - Block at commit time, not at write time; blocking mid-plan confuses the agent.
  - A short CLAUDE.md is "a fantastic forcing function" to wrap tooling in simple scripts.
- Armin Ronacher, https://lucumr.pocoo.org/2025/6/12/agentic-coding/: tools must be fast with clear errors, guarded against misuse (for example, `make dev` refusing a second instance).
- Simon Willison, https://simonwillison.net/2025/Sep/30/designing-agentic-loops/: a clear goal plus tests as the feedback loop. A single usage example in AGENTS.md is often enough for a tool.
- Relevance: the configurator already ships hooks and CLI checks. Prompts should point to them rather than re-describe what they enforce. (Official support: Part 1, C5.)

## I. Anti-patterns (consolidated)

26. Auto-generating CLAUDE.md with `/init` (HumanLayer, URL as in finding 2). [anecdotal]
27. Code-style guidance in always-loaded files. Models learn from existing code: "LLMs are in-context learners" (HumanLayer). [anecdotal]
28. Long mixed do/don't lists and contradictory rules across sections (MinusX, GPT-5 guide; findings 11, 12).
29. Hard numeric limits that get followed too literally (Breunig on Fable 5.1; finding 7). [anecdotal]
30. "Maximize" wording ("be THOROUGH") on proactive models (GPT-5 guide, Cursor; finding 5).
31. Prompts that mainly record past model failures and never get pruned. Simon Willison calls a system prompt "a detailed list of all of the things the model used to do before it was told not to do them." (Source page: https://simonwillison.net/2025/May/25/claude-4-system-prompt/ is the likely origin among the Willison pages read; the raw output does not pin it.)
32. Several writers in parallel with only partial context (Cognition, both posts; finding 21). Managers prescriptive beyond what they know (Cognition 2026).
33. Too many tools or skills with overlapping descriptions (Breunig, RAG-MCP: confusion above about 30; finding 15).
34. Quiz-style tests of a prompt (Jesse Vincent; finding 23). Generic quality metrics (Hamel and Shreya; finding 24).
35. Timestamps or changing content at the top of a prompt, which breaks caching (Manus; finding 17).
36. Breaking a task across turns or handoffs without the full spec (Breunig's clash figures; Cognition). Supports handing off "by reference to the full spec", which an ODD-style feature document already does.

---

# Part 3. Agreements and tensions

## Where official and community guidance agree

| Topic | Official (Part 1) | Community (Part 2) |
|---|---|---|
| Explain the reason for a rule | A2, A4 | 7 |
| Say what to do, not only what to avoid | A6 | 8 |
| Canonical examples, not edge-case lists; examples get copied | D2, D3 | 13 |
| Keep always-loaded context small, progressive disclosure | C1-C4, G2 | 2, 14, 18 |
| Contradictions hurt; review for conflicts | B6 | 12, 28 |
| Deterministic enforcement over prompt text | C5 | 25 |
| Evals before prose; observe real failures | G5, I2 | 23, 24 |
| Subagents return condensed results | C8 | 22 |
| Skill description is the trigger | G1 | 19, 20 |
| Remove rules that patch old models | A3, E1, E2, I2 | 4, 31 |

## Tensions and how they resolve

### 1. Capitals, emphasis and absolutes

- Official: aggressive wording over-triggers on current Claude models (A3, measured on Opus 4.6); "never" is read as absolute (A4, measured on Fable 5.2); the Claude Code page says piling on emphasis mostly makes Claude over-apply the rule and sends unbendable rules to hooks.
- Community: weak evidence that capitals help (finding 5: +2-3%, 10 samples, [small-n]); other vendors (OpenAI, Gemini) also warn against it. Production prompts and some practitioners still use capitals for observed failures (finding 6: MinusX, Huntley, superpowers, Claude Code's own prompt).
- Records of error: the community note that Claude Code memory docs suggest "IMPORTANT"/"YOU MUST" was from memory and is superseded by A3. A related official wrinkle: the skills best-practices page says Claude A "might recommend … stronger language such as 'MUST filter'" (G5); the official researcher reads that as description, not recommendation.
- Reconciliation (community researcher): reserve emphasis for a few rules backed by observed failures, and give the reason alongside each. Official guidance goes further: if a rule cannot bend, enforce it with a hook or deny rule instead.

### 2. Named specialist subagents vs. a single writer or clones

- Official: focused single-purpose subagents with limited tools (F3), but standing delegation lines cause over-delegation (F5), and "a fresh reviewer does help … which is a different thing from delegating."
- Community: Willison accepts specialist reviewer, test-runner and debugger agents (22); Shrivu Shankar prefers Master-Clone and calls custom subagents "brittle"; Cognition 2026 favors a single writer plus a clean-context reviewer (21).
- Reconciliation: they agree on read-only parallelism, condensed returns, clean-context reviewers and single-threaded writes. Disagreement remains over how much behavior should live in named-agent prompts versus the handoff. This needs a leash design decision, not a source answer.

### 3. Prompt size

- Claude Code team and Breunig say prompts "need to be exhaustive and continually evolving" (community researcher's summary; see the Breunig and nilenso sources in finding 4).
- HumanLayer, IFScale and Chroma argue for a minimal instruction count (1, 2, 14). Official: under 200 lines per CLAUDE.md, shorter when lines get lost (C3, A3).
- Reconciliation: keep the always-loaded core tiny; push detail into skills that load on trigger (C4, G2, finding 18).

### 4. Reasons vs. narration

- A2 and finding 7 say to explain why. G3 says "State what to do rather than narrating how or why." Practical reading: give a reason where it changes behavior (scope, exception); cut narration that does not.

### 5. Position and reminders vs. "short core"

- Findings 3 and 9 and official B5 support restating critical rules at the end of long prompts. This conflicts mildly with a minimal-instruction goal and with the duplication/contradiction risk (B6). Use sparingly, for the few terminal or report-format rules only.

### 6. Verification instructions

- Official E2 (measured on Opus 5): explicit verification instructions cause over-verification, except low-effort small models. Community finding 20 reports that a forced explicit check raises skill activation to 100% [small-n, Sonnet 4.5]. These concern different behaviors (verifying work vs. selecting a skill) and different models; they are not in direct conflict, but neither should be generalized.

### 7. Model-version drift

- Many official findings are model-specific (Opus 4.5/4.6, 4.8, 5, 5.5, Fable 5.2, Haiku 5.5, Sonnet 5.5). Community studies often used older models (Sonnet 4.5, Haiku 4.5, claude-3.x, GPT-4o-mini). Read evidence labels and model notes before turning a finding into a rule.

---

# Part 4. Implications for leash prompt assets

These are the researchers' readings, not source text. Treat them as interpretation to confirm in the T3 style guide.

## From the official researcher ("what this means for the ~48 files")

The orchestrator and ODD rules loaded in the researcher's session use many patterns Anthropic now flags:

- Absolute "never" and "MUST" rules without a stated scope (A3, A4).
- Standing orders to delegate and to run an independent verifier (E2, F5).
- "Do not end the turn" continuation pressure (E1). Fable 5.2 and Opus 5.5 are the exception: a precise list of the stops you do not want, plus the stops you do want, is endorsed (E8).
- Very long files that load every session (C3).

Anthropic's direction for these:

- Move hard guarantees into hooks, deny rules or `lsh` checks (C5).
- Rewrite absolute rules with their scope and reason (A2, A4).
- Move procedures into on-demand skills with descriptions that put the key use case first (C4, G1).
- Keep subagent descriptions short and their bodies focused, with the four-part brief (F2-F4).
- Write skill guidance as standing instructions and front-load the important lines (G3).

## From the community researcher ("Relevance" notes)

- Budget instructions that load together in one session (rules plus orchestrator plus skill descriptions), counting instructions rather than words (findings 1, 2).
- Keep prompts for small or fast workers (Haiku-class) much shorter than the orchestrator's (finding 1).
- Put each file's one or two most important rules first and restate critical ones at the end of long skills and handoffs. Report-format rules for workers are "terminal" constraints: restate them at the end of the handoff and check them in code (findings 3, 9).
- A from-scratch rewrite is the moment to drop rules that only patched older models (finding 4).
- Reserve emphasis for a few observed, high-cost failures and give the reason with each (findings 5-7).
- Do not load rules for other workflows into every session; near-relevant guidance is the most harmful distractor (finding 14).
- Treat skill and tool descriptions as a list that can overlap; make trigger wording match the words that appear in context and test activation (findings 15, 20).
- Make cross-file conflict review (orchestrator vs. rules vs. skill) a required rewrite step (finding 12).
- The design "parent owns git, bounded writers with disjoint edit surfaces, verifier gets no parent conclusion" matches Cognition's 2026 findings. Handoffs should say explicitly what the child does not share, and hand off by reference to the full spec (findings 21, 36).
- Decide deliberately how much behavior lives in named-agent prompts versus the handoff (finding 22).
- Check the rewrite against transcripts of the current prompts' failures, not imagined ones; mechanically check rules such as "end with a Risk line" (finding 24).
- Point prompts at the hooks and CLI checks the configurator already ships rather than re-describing what they enforce (finding 25).

## Combined direction (as recorded in the task log, L5)

Drop emphasis and absolutes, standing delegate/verify orders and continuation pressure; keep the always-on core short, put procedures in skills, and put guarantees in hooks.

---

# Sources

## Official Anthropic sources (24)

1. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices (the old docs.claude.com `claude-4-best-practices` URL redirects here)
2. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5-5
3. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5
4. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2
5. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-4-8
6. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5-5
7. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-haiku-5-5
8. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/overview
9. https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
10. https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview
11. https://platform.claude.com/docs/en/test-and-evaluate/strengthen-guardrails/reduce-hallucinations
12. https://code.claude.com/docs/en/memory
13. https://code.claude.com/docs/en/sub-agents
14. https://code.claude.com/docs/en/skills
15. https://code.claude.com/docs/en/output-styles
16. https://code.claude.com/docs/en/best-practices
17. https://code.claude.com/docs/en/features-overview
18. https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents (publication date not recorded)
19. https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills (Oct 16, 2025)
20. https://www.anthropic.com/engineering/building-effective-agents (Dec 19, 2024; the page notes some tooling has changed)
21. https://www.anthropic.com/engineering/writing-tools-for-agents (Sep 11, 2025)
22. https://www.anthropic.com/engineering/multi-agent-research-system (Jun 13, 2025)
23. https://claude.com/blog/best-practices-for-prompt-engineering (Nov 10, 2025)
24. https://claude.com/blog/steering-claude-code-skills-hooks-rules-subagents-and-more (Jun 18, 2026)

## Community and expert sources

Fetched successfully:

- https://www.humanlayer.dev/blog/writing-a-good-claude-md
- https://cognition.com/blog/dont-build-multi-agents
- https://cognition.com/blog/multi-agents-working
- https://www.dbreunig.com/2025/06/22/how-contexts-fail-and-how-to-fix-them.html
- https://www.dbreunig.com/2025/06/26/how-to-fix-your-context.html
- https://www.dbreunig.com/2026/04/04/how-claude-code-builds-a-system-prompt.html
- https://www.dbreunig.com/2026/09/07/what-we-can-learn-from-claude-s-fable-5-1-system-prompt.html
- https://blog.nilenso.com/blog/2026/02/10/how-system-prompts-define-agent-behaviiour/
- https://simonwillison.net/2025/Oct/16/claude-skills/
- https://simonwillison.net/2025/Jun/27/context-engineering/
- https://simonwillison.net/2025/May/25/claude-4-system-prompt/
- https://simonwillison.net/2025/Sep/30/designing-agentic-loops/
- https://simonwillison.net/guides/agentic-engineering-patterns/subagents/
- https://simonwillison.net/2025/Nov/2/how-i-use-every-claude-code-feature
- https://blog.sshh.io/p/how-i-use-every-claude-code-feature
- https://arxiv.org/abs/2507.11538 and https://arxiv.org/html/2507.11538
- https://arxiv.org/abs/2603.23530
- https://arxiv.org/abs/2307.03172
- https://arxiv.org/abs/2404.12272
- https://www.trychroma.com/research/context-rot
- https://blog.fsck.com/2025/10/09/superpowers/
- https://raw.githubusercontent.com/obra/superpowers-skills/35c29f0fe22881149a991eca1276c148567a7c29/skills/meta/writing-skills/SKILL.md
- https://raw.githubusercontent.com/obra/superpowers/main/skills/using-superpowers/SKILL.md
- https://gail.wharton.upenn.edu/research-and-insights/call-me-a-jerk-persuading-ai/
- https://minusx.ai/blog/decoding-claude-code/
- https://hamel.dev/blog/posts/evals-faq/ (partial: first 100k of 156k characters)
- https://developers.openai.com/cookbook/examples/gpt-5/gpt-5_prompting_guide
- https://developers.openai.com/cookbook/examples/gpt4-1_prompting_guide
- https://manus.im/blog/Context-Engineering-for-AI-Agents-Lessons-from-Building-Manus
- https://github.com/humanlayer/advanced-context-engineering-for-coding-agents/blob/main/ace-fca.md
- https://github.com/humanlayer/12-factor-agents (factor titles only; the factor bodies were not included in the fetch)
- https://eugeneyan.com/writing/prompting/
- https://ghuntley.com/ralph/
- https://harper.blog/2025/02/16/my-llm-codegen-workflow-atm/
- https://rlancemartin.github.io/2025/06/23/context_engineering/
- https://www.philschmid.de/context-engineering
- https://www.philschmid.de/gemini-3-prompt-practices
- https://www.s-anand.net/blog/shouting-at-llms/
- https://scottspence.com/posts/measuring-claude-code-skill-activation-with-sandboxed-evals

Cited indirectly (not fetched directly; claims taken from a fetched source that cites them):

- https://twitter.com/karpathy/status/1937902205765607626 (Karpathy tweet, via Willison)
- arXiv 2505.06120 (prompt split across turns, via Breunig)

Seen only in search snippets (not opened; not relied on): Piebald-AI claude-code-system-prompts repo (https://github.com/Piebald-AI/claude-code-system-prompts), deepwiki spences10 hook pages (https://deepwiki.com/spences10/claude-skills-cli/7.2-hook-types-and-success-rates), the Tom's Guide Gemini article, Jesse Vincent's later superpowers releases.

Failed or unusable:

- https://cognition.ai/blog/dont-build-multi-agents redirected; re-fetched successfully at cognition.com.
- https://research.trychroma.com/context-rot redirected; re-fetched at trychroma.com.
- The old cookbook.openai.com URLs redirected; re-fetched at developers.openai.com.
- https://docs.cloud.google.com/vertex-ai/generative-ai/docs/start/gemini-3-prompting-guide served an SDK quickstart, not prompting guidance. Unusable; Phil Schmid's post was used instead.
- Not covered (not fetched, so no claims made): Lilian Weng, Harper Reed beyond the codegen workflow post, the SIGBOVIK "Uppercase Is All You Need" paper.
