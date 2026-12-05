# What Anthropic recommends for prompting current Claude models

Research report, written 2026-12-05. Scope: Anthropic's own guidance for authoring the prompt artifacts that a Claude Code configurator installs: subagent definitions, Agent Skills, CLAUDE.md and rules files, orchestrator-to-subagent delegation prompts, tool descriptions, and hook messages. Only primary Anthropic sources were used (platform.claude.com, code.claude.com, anthropic.com, claude.com, and the anthropics GitHub organization). Every source was fetched on the access date. The guidance covers the Claude 4.x and 5 families as the docs list them on that date (Haiku 4.5 through Opus 5.5, Sonnet 5.5, Haiku 5.5, Fable 5.2 and Mythos 5.2).

Conventions in this report:

- "Source:" lines give the URL that supports each finding. The full list with titles and dates is in section 5.
- Short quotations are marked with quotation marks. Everything else is paraphrase.
- **Unverified** marks a point that I could not confirm in a fetched primary source.
- **Conflict** marks places where sources disagree. The newest source wins unless noted otherwise.

---

## 1. Executive summary

These are the principles with the most leverage, in rough order of impact.

1. **Write plainly, without shouting.** Current models follow a plainly worded line. ALL CAPS, "IMPORTANT", "CRITICAL" and "You MUST" now mostly make Claude over-apply the rule or overtrigger on tools and skills. Anthropic's current Claude Code docs list "Add IMPORTANT or ALL CAPS" under advice you can stop following. Source: https://code.claude.com/docs/en/best-practices, https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices
2. **Give the reason with the rule.** Claude generalizes from an explanation. A constraint with its motivation ("this is read by a text-to-speech engine, so...") works better and transfers better to related cases than a bare "NEVER". Source: prompting best practices; skill-creator SKILL.md.
3. **Scope every absolute rule.** Newer models treat "never" as absolute and follow cautious rules literally. Write "ask before deleting files" rather than "never delete files", and name the steps that need no approval. Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2
4. **Only write what Claude cannot work out.** For every line in an always-loaded file, ask whether Claude would make a mistake without it. Do not describe architecture or file layout that Claude can read from the repo. Source: https://code.claude.com/docs/en/best-practices, https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
5. **Keep always-loaded context small, and load the rest on demand.** Keep CLAUDE.md under 200 lines. Put rules for part of the codebase in path-scoped rules, procedures in skills, and the detail of a subagent in its body rather than its description. Source: https://code.claude.com/docs/en/memory, https://claude.com/blog/harnessing-claudes-intelligence
6. **Descriptions are routing logic.** For a skill or subagent, the description is the only text Claude sees when it decides whether to use it. Say what the artifact does and when to use it, with concrete trigger terms, in third person, and put the key use case first. Source: skill authoring best practices; https://code.claude.com/docs/en/sub-agents
7. **Prefer deterministic enforcement for rules that cannot bend.** A rule that must hold every time belongs in a hook, a deny rule or a tool restriction, not in stronger wording. If you keep adding emphasis to a line and Claude still misses it, that is the signal. Source: https://code.claude.com/docs/en/best-practices
8. **Brief subagents like a capable colleague who has no context.** A subagent sees none of the parent's conversation. Each delegation needs an objective, an output format, guidance on tools and sources, and clear task boundaries. Restate critical rules in the delegation prompt. Source: https://www.anthropic.com/engineering/multi-agent-research-system, https://code.claude.com/docs/en/sub-agents
9. **Damp delegation and verification on newer models.** Opus 4.6, Opus 5 and Fable 5.2 delegate readily and verify their own work. Remove standing "always delegate" and "use a subagent to verify" lines, and say when delegation is and is not worth its cost. Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5, Fable 5.2 guide.
10. **Retest and prune scaffolding with each model.** Instructions written for older models (anti-laziness, "think hard", "if in doubt use the tool", forced status updates, context-anxiety workarounds) now cause over-work, over-triggering or no effect. Remove one component at a time and measure. Source: https://claude.com/blog/harnessing-claudes-intelligence, https://www.anthropic.com/engineering/harness-design-long-running-apps
11. **Say what to do, not only what to avoid.** Positive instructions and positive examples steer better than prohibitions. Match the prompt's formatting to the output you want. Source: prompting best practices; Opus 5 and Sonnet 5 guides.
12. **Be concrete and checkable.** "Run `npm test` before committing" beats "test your changes". Give Claude a check to run so it can confirm it is done. Source: https://code.claude.com/docs/en/memory, https://code.claude.com/docs/en/best-practices
13. **Remove contradictions and stale cautions.** When two instructions conflict, Claude may pick either one. Cautions piled up in memory and rules files cause unneeded approval requests and stalls. Audit regularly (`/doctor prompt-audit`). Source: https://code.claude.com/docs/en/memory, Fable 5.2 guide.
14. **Write hook text as facts, not commands.** Injected context phrased as out-of-band system orders can trigger Claude's prompt-injection defenses. "This repo uses `bun test`" works; an imperative "SYSTEM: you must..." may be shown to the user instead of followed. Source: https://code.claude.com/docs/en/hooks
15. **Do not ask for reasoning in the output.** On current models, prompts, skills and tool parameters that ask Claude to write out its thinking can be refused (`reasoning_extraction`). Ask for a short explanation or a summary of actions. Effort, not "think step by step", controls thinking depth. Source: Opus 5, Opus 5.5 and Fable 5.2 guides; https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools

---

## 2. Findings by topic

### 2.0 Cross-cutting prompt-writing guidance

These findings apply to every artifact type in sections 2.1 to 2.5.

**Be clear, direct and specific.** Treat Claude as "a brilliant but new employee who lacks context on your norms and workflows." The key test is to show the prompt to a colleague with minimal context. If they would be confused, Claude will be too. Use numbered steps when order or completeness matters. Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices

**Explain why.** Anthropic's example replaces "NEVER use ellipses" with a sentence that gives the reason (a text-to-speech engine cannot pronounce them). The docs say Claude "can generalize from the explanation." Source: same page.

**Find the right altitude.** System prompts sit in a zone between two failures: brittle hardcoded if-else logic, and vague high-level guidance that assumes shared context. Aim for the smallest set of high-signal tokens that fully describes the behavior; "minimal does not necessarily mean short." Start with a minimal prompt on the best model, then add instructions and examples only for failures you observe. Source: https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents

**Structure.** Separate sections with XML tags or Markdown headers. XML tags help when a prompt mixes instructions, context, examples and variable inputs. Use consistent, descriptive tag names and nest them for hierarchy. For CLAUDE.md, the docs recommend Markdown headers and bullets over dense paragraphs. Source: prompting best practices; context engineering post; https://code.claude.com/docs/en/memory

- **Conflict:** the claude.com blog "Best practices for prompt engineering" (Nov 2025) says not to default to XML tags, because clear headings, whitespace and plain language usually suffice. The platform docs still recommend XML for complex mixed content. Both agree: use structure, and reach for XML when content types mix. Source: https://claude.com/blog/best-practices-for-prompt-engineering

**Examples.** Examples are "one of the most reliable ways" to steer format, tone and structure. Make them relevant, diverse and wrapped in `<example>` tags; 3 to 5 is the docs' default. Curate a few canonical examples rather than a "laundry list" of edge cases. Newer models follow examples closely, so each example must show only behavior you want. Positive examples of the desired style work better than instructions about what not to do. Source: prompting best practices; context engineering post; claude.com prompting blog; https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5

- **Conflict:** the docs suggest 3 to 5 examples; the claude.com blog suggests starting with one and adding more only if needed. Treat 3 to 5 as an upper default and add examples only where output quality depends on them.

**Roles.** A one-sentence role in a system prompt focuses behavior and tone. Elaborate personas are usually unnecessary; "Don't over-constrain the role." Source: prompting best practices; claude.com prompting blog.

**Positive framing and format control.** Tell Claude what to do instead of what not to do ("write in flowing prose paragraphs" rather than "no markdown"). The style of the prompt shapes the style of the output: less Markdown in the prompt gives less Markdown in the response. Source: prompting best practices.

**Literal instruction following.** Sonnet 5 and newer models read instructions literally, especially at lower effort. They do not silently generalize an instruction from one item to another. If you want a rule applied broadly, state the scope ("apply this to every section, not just the first"). If you want Claude to act rather than suggest, say so ("Change this function", not "Can you suggest changes"). Source: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5, prompting best practices.

**Emphasis and aggressive language.** Opus 4.5 and later "are also more responsive to the system prompt than previous models." Prompts written to fix undertriggering on tools or skills now cause overtriggering; the fix is to "soften any aggressive language" and write "Use this tool when..." rather than "CRITICAL: You MUST use this tool when...". Remove blanket lines such as "If in doubt, use [tool]". Source: prompting best practices.

- Anthropic's Claude Code best practices (current version) say older models sometimes needed emphasis but "Current ones follow a plainly worded line, and piling on emphasis mostly makes Claude over-apply the rule." If a line keeps getting missed, either the file is too long or the rule belongs in a hook. Source: https://code.claude.com/docs/en/best-practices
- The skill-creator skill calls ALWAYS/NEVER in caps "a yellow flag" and asks the author to explain the why instead. Source: https://raw.githubusercontent.com/anthropics/skills/main/skills/skill-creator/SKILL.md
- **Conflict:** Anthropic's own sample prompts still contain some emphasis (for example "you MUST read the file before answering" in the anti-hallucination sample, and "DO NOT use ordered lists" in the formatting sample). The skill authoring guide mentions that iterating might lead to "stronger language such as 'MUST filter'". The long-running-harness post used "It is unacceptable to remove or edit tests...". The 2025 version of "Claude Code best practices" recommended "IMPORTANT" and "YOU MUST" to improve adherence; that URL now redirects (308) to the current docs page, which reverses the advice. Reading of the sources together: emphasis is a rare, targeted tool for a single high-stakes rule that testing shows is being missed, not a default register.

**Over-prompting for thoroughness.** Opus 4.6 and later do more upfront exploration. Replace blanket defaults ("Default to using [tool]") with targeted guidance ("Use [tool] when it would enhance your understanding"). Lines such as "keep going, loop until done, don't be lazy" are "more likely to cause over-work than fix a stall." Phrases such as "think hard" or "be thorough" are ordinary text that nudge within the effort setting; effort is the real control. `be ambitious` is still useful because it tells Claude about scope, which only you know. Source: prompting best practices; https://code.claude.com/docs/en/best-practices

**Over-engineering and scope.** Opus 4.5 and 4.6 tend to add files, abstractions and flexibility nobody asked for. Opus 5 can widen the task. The docs give sample text that limits scope (no unrequested features, no comments on unchanged code, no defensive code for impossible cases, no one-off abstractions) and a sample that says "Deliver what was asked, at the scope intended." Source: prompting best practices; Opus 5 guide.

**Code ownership.** On Fable 5.2, one sentence that says the code base is the model's own ("You are the owner and long-term maintainer of this codebase, and its design is up to you.") raised consolidation of duplicated code from under 10 percent to about 75 percent of runs, at a cost of 70 to 80 percent more output tokens and unrequested changes. A scope-limiting rule earlier in the prompt did not cancel it. Leave it out where the user owns the code and wants minimal change. Source: Fable 5.2 guide.

**Verification and self-correction.** The general guide still suggests appending "verify your answer against [criteria]". Opus 5 verifies on its own, and verification instructions carried over from older prompts cause over-verification; "remove these instructions rather than rewriting them." The same applies to "double-check your answer". Source: prompting best practices; Opus 5 guide.

**Thinking.** Claude 4.6 and later use adaptive thinking; on Opus 5.5 and the Fable/Mythos 5.x models it is always on. The effort parameter is the main control. On Fable 5.2, an instruction to "answer directly without deliberating" did not stop thinking at medium effort and above, so remove such lines and lower effort. Prefer general instructions ("think thoroughly") over hand-written step-by-step plans, because Claude's reasoning often exceeds what a human would prescribe. Source: prompting best practices; Fable 5.2 guide; Opus 5.5 guide.

**Reasoning in the response.** Prompts, skills and tool descriptions that ask the model to write its reasoning verbatim or in a fixed format may be refused with the `reasoning_extraction` category on Opus 5, Opus 5.5 and Fable 5.2. Ask for a short explanation of the answer or a summary of actions instead. For tool parameters, "ask for a short explanation or the supporting evidence", not the model's step-by-step reasoning. Source: Opus 5, Opus 5.5 and Fable 5.2 guides; https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools

**Finishing long tasks.** Fable 5.2 and Opus 5.5 sometimes end a turn early: with a summary that announces the next step, an offer to continue, a list of non-blocking decisions, or a "good place to report". The guides offer sample system-prompt text that names these four early stops and the stops that are wanted (nothing can move without the user, or the blocker is deliberately protected). Both samples keep confirmation for risky or destructive actions. Opus 5.5's guide says to add such text from the first request of a session and to leave it out of human-in-the-loop applications. Source: Fable 5.2 and Opus 5.5 guides.

**Approvals.** Be specific about which actions need confirmation. In Anthropic's testing, listing "sending messages to people outside this conversation" among steps that need approval made Fable 5.2 hold back about half of its routine requests to colleagues. When approving, say exactly what is approved ("Yes, run the migration on the staging database"), not "go". Source: Fable 5.2 guide.

**Reversibility.** For autonomy and safety, the docs give a sample that allows local, reversible actions and asks before destructive, hard-to-reverse or shared-system actions, with a short list of examples, and that forbids bypassing safety checks (such as `--no-verify`) as a shortcut. Source: prompting best practices.

**Final reports.** For handoffs read by people who did not see the work, Fable 5.2's guide gives a "Communicating clearly" block: write for an intelligent but low-context reader, put key points first, avoid invented terms and abbreviations, use short active sentences in the style of ASD-STE100 Simplified Technical English, prose where ideas connect and bullets for separate items. The same guide warns that hard style limits ("one instruction per sentence, in 20 words or fewer") make prose choppy on a model that follows them closely. Source: Fable 5.2 guide.

**How Anthropic writes its own system prompts.** The published claude.ai system prompt for Opus 5.5 (entries dated September 22, October 27 and November 9, 2026) is written mostly in third person ("Claude is cautious about sharing personal opinions..."), organized into XML-tagged sections (`<tone_and_formatting>`, `<refusal_handling>`, `<user_wellbeing>` and others), and uses `<example>` blocks with `<rationale>` tags that explain why a response is right. Reasons are given inline ("since narrating the boundary teaches how to reframe around it"). Across three versions of about 4,700 words each, I counted six uses of MUST or NEVER in capitals, and none of IMPORTANT, ALWAYS or CRITICAL. This is observational, not a stated rule. Source: https://platform.claude.com/docs/en/release-notes/system-prompts/claude-opus-5-5

### 2.1 (a) Claude Code subagent definitions

**File format and fields.** A subagent is a Markdown file with YAML frontmatter; the body becomes its system prompt. Only `name` and `description` are required. Other fields include `tools`, `disallowedTools`, `model`, `permissionMode`, `maxTurns`, `skills`, `mcpServers`, `hooks`, `memory`, `effort`, `isolation`, `background` and `omitClaudeMd`. Field names must match exactly; "Claude Code ignores a field it doesn't recognize without reporting an error." Source: https://code.claude.com/docs/en/sub-agents

**What the subagent receives.** The body plus basic environment details, "not the Claude Code system prompt." A non-fork subagent does not see the parent's conversation history, invoked skills or files already read; it works only from the delegation message. CLAUDE.md does load in subagents (Explore and Plan skip it), but the docs recommend restating critical rules in the delegation prompt. Output styles and the parent's auto memory do not reach non-fork subagents. Implication: the body must stand on its own, and it cannot rely on instructions that live only in the main system prompt or the output style. Source: same page; https://code.claude.com/docs/en/output-styles

**Description.** "Claude uses each subagent's description to decide when to delegate tasks." Write descriptions that single out one subagent, specific enough to route correctly. Descriptions cost context: when their combined size passes 15,000 tokens, Claude Code warns at startup. Trim descriptions and move detail into the body, "which only loads when that subagent runs." The docs' examples are one or two sentences: what it does, then when to use it ("Reviews changed files against the spec they were built from. Use after implementing a feature, before opening the PR."). Source: https://code.claude.com/docs/en/sub-agents, https://code.claude.com/docs/en/best-practices

- **Conflict:** the subagent docs say to include phrases like "use proactively" to encourage automatic delegation. The model guides for Opus 4.6, Opus 5 and Fable 5.2 say these models already delegate readily, and that standing instructions to delegate in system prompts, skills and agent files are the first thing to review when delegation is excessive. Use "use proactively" only where testing shows the subagent is undertriggered.

**Body.** The docs' example bodies are short: a one-line role, what to do "When invoked" as numbered steps, a checklist, and the shape of the output (for example findings ordered by priority with concrete fixes). The best-practices reviewer example adds the context that matters ("You're reviewing code you didn't write"), the criteria, and what to skip ("Skip style"). Design focused subagents that each "excel at one specific task." Source: https://code.claude.com/docs/en/sub-agents, https://code.claude.com/docs/en/best-practices

**Tool restriction is enforcement; prompt text is not.** Grant only the tools needed. A `tools: Read, Grep, Glob` reviewer "can't edit anything, and that limit is enforced by Claude Code rather than requested in a prompt." Allowing Bash still allows writes through Bash; use a `PreToolUse` hook for conditional rules. In the docs' read-only database example, the body tells the agent to refuse writes and the hook is the backstop. To stop a subagent from spawning its own subagents, omit `Agent` from its `tools` (nesting is allowed up to three levels by default). Source: same pages.

**Model choice and cost.** Subagents cost tokens and sometimes time, because a fresh subagent must regather context. "Handing the same task to a subagent doesn't make the answer any better"; a fresh reviewer helps because it has not seen the reasoning. Use `model: haiku` for simple jobs, and ask for short summaries back. Source: https://code.claude.com/docs/en/best-practices

**Memory.** With `memory` set, the first 200 lines or 25 KB of the subagent's `MEMORY.md` load into its system prompt. The docs recommend telling the subagent in its body to consult memory before work and update it afterwards. Keep in mind the Fable 5.2 warning that memory accumulates stale cautions. Source: https://code.claude.com/docs/en/sub-agents; Fable 5.2 guide.

**Preloaded skills.** `skills:` injects full skill content at startup; it controls preloading, not access. Source: https://code.claude.com/docs/en/sub-agents

### 2.2 (b) Agent Skills (SKILL.md)

**How loading works.** Level 1, name and description, is always in the system prompt (about 100 tokens per skill). Level 2, the SKILL.md body, loads when triggered (the docs say under 5k tokens). Level 3, bundled files, costs nothing until read; scripts run through bash and only their output enters context. Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview, https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills

**Claude Code specifics.** Once loaded, a skill's content stays in context across turns, "so every line is a recurring token cost." Claude Code does not re-read the skill file later, "so write guidance that should apply throughout a task as standing instructions rather than one-time steps." After compaction, each skill's most recent invocation is re-attached, keeping its first 5,000 tokens, within a shared 25,000-token budget. Put the most important content first. Source: https://code.claude.com/docs/en/skills

**Description: the trigger.** The description is the main triggering mechanism and must say what the skill does and when to use it, with specific key terms. "Always write in third person" because the description is injected into the system prompt ("Processes Excel files...", not "I can help you..." or "You can use this..."). Avoid vague descriptions such as "Helps with documents". The skill-creator puts all "when to use" guidance in the description, not the body. Source: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices; skill-creator.

- Limits: the platform spec caps `description` at 1,024 characters and `name` at 64 characters (lowercase letters, digits and hyphens, no "anthropic" or "claude"). In Claude Code, the combined `description` and `when_to_use` text is truncated at 1,536 characters in the skill listing, so "Put the key use case first". Claude Code also accepts more frontmatter fields than claude.ai and the API, which reject unknown fields. Source: skill authoring best practices; https://code.claude.com/docs/en/skills
- **Conflict:** skill-creator says to make descriptions "somewhat 'pushy'" because Claude tends to undertrigger skills. The prompting best practices say Opus 4.5 and later overtrigger when prompts use aggressive language. Reconciled reading: be inclusive about trigger contexts and phrasings (breadth), not loud (emphasis), and test with should-trigger and near-miss should-not-trigger queries.

**Body: concise, and only what Claude lacks.** "The context window is a public good." The default assumption is that "Claude is already very smart": challenge each paragraph with "Does this paragraph justify its token cost?" The docs' good example is about 50 tokens of instruction plus code; the bad example spends about 150 tokens explaining what a PDF is. Claude Code adds: "State what to do rather than narrating how or why." Source: skill authoring best practices; https://code.claude.com/docs/en/skills

- **Tension, not conflict:** "state what to do rather than narrating how or why" (Claude Code skills page) versus "explain the why" (skill-creator, general prompting guide). Reconciled reading: give a short reason where it changes how a rule generalizes; cut background narration Claude already knows.

**Degrees of freedom.** Match specificity to fragility. High freedom (prose heuristics) when many approaches are valid; medium (pseudocode or a parameterized template) when a preferred pattern exists; low (an exact script, "Do not modify the command") when operations are fragile or order matters. The analogy is a narrow bridge with cliffs versus an open field. Source: skill authoring best practices.

**Progressive disclosure.** Keep the SKILL.md body under 500 lines. Split detail into reference files that SKILL.md names, and say when to read each one. Keep references one level deep from SKILL.md, because Claude may only preview files referenced from other referenced files. Give reference files longer than 100 lines a table of contents (skill-creator says 300). Organize multi-domain content by domain so Claude reads only the relevant file. Name files descriptively. Say explicitly whether a script should be run or read. Source: skill authoring best practices; skill-creator; https://code.claude.com/docs/en/skills

**Content rules.** Avoid time-sensitive statements (put deprecated material in an "old patterns" section). Use one term for one concept throughout. Give a default instead of many options, with one escape hatch. Use fully qualified MCP tool names (`ServerName:tool_name`). Use templates (strict or flexible, matching your needs) and input/output examples where output quality depends on them. Use checklists and validate-fix-repeat loops for multi-step work. Source: skill authoring best practices.

**Invocation control.** `disable-model-invocation: true` for workflows with side effects or where timing matters (deploy, commit); its description is then not placed in context. `user-invocable: false` for background knowledge that is not a command. `context: fork` runs the skill in an isolated subagent; it "only makes sense for skills with explicit instructions", because a forked skill with only guidelines and no task returns nothing useful. Source: https://code.claude.com/docs/en/skills

**What belongs in a skill.** Create a skill when you keep pasting the same procedure into chat, or when a CLAUDE.md section has grown into a procedure rather than a fact. "The CLAUDE.md rule applies to skills too: only write down what Claude can't find on its own." Source: https://code.claude.com/docs/en/skills, https://code.claude.com/docs/en/best-practices

**Evaluation-driven authoring.** Build evaluations before writing extensive documentation: run Claude without the skill, record failures, write three scenarios, measure a baseline, write minimal instructions that close the gaps, iterate. Develop with one Claude instance ("Claude A") and test with a fresh one ("Claude B"); in Claude Code, test in fresh sessions because "leftover context from authoring the skill will mask gaps." Test with every model you plan to use: what works for Opus may need more detail for Haiku. For triggering, skill-creator uses about 20 realistic queries (should-trigger and near-miss should-not-trigger) with a held-out split, choosing the description "by test score rather than train score to avoid overfitting." Generalize from feedback rather than patching single examples; if a problem persists, try a different framing rather than more constraints. Source: skill authoring best practices; https://code.claude.com/docs/en/skills; skill-creator.

**Security.** Skills can direct Claude to run code and call tools. Install only from trusted sources, audit bundled scripts, and be careful with skills that fetch external content. Source: Agent Skills overview; engineering post.

### 2.3 (c) CLAUDE.md, rules and memory files

**How it is delivered.** "CLAUDE.md content is delivered as a user message after the system prompt, not as part of the system prompt itself." It is context, not enforced configuration, and there is "no guarantee of strict compliance, especially for vague or conflicting instructions." For system-prompt-level instructions, use `--append-system-prompt`. Source: https://code.claude.com/docs/en/memory

**Size.** Target under 200 lines per CLAUDE.md file. "Longer files consume more context and reduce adherence." Imports (`@path`) help organization but do not reduce context cost. Claude Code warns at startup when a file is over the recommended length, or when files that are each within it add up past a combined limit; each CLAUDE.md, rules file and import counts separately. Source: same page.

**Content test.** Every line takes "a little of Claude's attention on every task." Keep only what Claude cannot work out from the code:

- How to confirm work: exact test, typecheck and lint commands, and how to run one test.
- Places where the code misleads: an old pattern new code must not copy, a directory that looks unused but is live.
- Decisions that are not in the repo: which helper the team settled on, how deploys work.
- Anything you have had to correct twice.

Do not describe architecture and file layout ("Claude reads the repo itself"). Personal preferences go in `CLAUDE.local.md`. `/init` gives a starting point, after which "the work is mostly removing lines." Source: https://code.claude.com/docs/en/best-practices

**Wording.** Write instructions concrete enough to verify: "Use 2-space indentation" rather than "Format code properly"; "Run `npm test` before committing" rather than "Test your changes"; "API handlers live in `src/api/handlers/`" rather than "Keep files organized". Group related instructions under headers and bullets. Source: https://code.claude.com/docs/en/memory

**Consistency.** If two instructions contradict each other, "Claude may pick one arbitrarily." This holds across CLAUDE.md files, nested files and rules, and across user-level and project-level rules: "Neither set overrides the other." Audit with `/doctor prompt-audit`, which looks for instructions written for older models, references to missing files or commands, and contradictions. The audit covers CLAUDE.md, AGENTS.md, rules, skills, commands, subagents and output styles. Source: same page.

**Rules files.** `.claude/rules/*.md` without `paths` frontmatter load at launch with the same priority as `.claude/CLAUDE.md`. With `paths` globs, a rule loads only when Claude works with matching files. User-level rules in `~/.claude/rules/` apply to every project and load before project rules. For task-specific instructions that need not be in context all the time, use skills. Source: same page; https://code.claude.com/docs/en/best-practices

**When the file is not followed.** "If Claude keeps ignoring a line that is in CLAUDE.md, adding IMPORTANT probably won't fix it." Either the file is long enough that the line gets lost, or it is a rule that cannot have exceptions and belongs in a hook. Conversely, delete hooks that only encode preferences and let Claude decide. Source: https://code.claude.com/docs/en/best-practices

**Deterministic versus non-deterministic.** Prompts, CLAUDE.md and model-invoked skills are things Claude decides on. Hooks, deny rules, sandboxing and managed settings are things Claude Code enforces. "Most of the time, you want Claude to decide": almost every guideline has exceptions, and with the code in front of it Claude is usually better placed to judge. Use the deterministic kind for what must always or never happen. Source: same page.

**Accumulated cautions.** Cautious instructions build up through memory, notes and instruction files, and newer models follow them closely, asking for approval they do not need. This was seen mostly when several agents worked together. Remove notes whose reason no longer holds, name the steps that need no approval, narrow stopping conditions such as "stop and review at the first error", and rewrite absolute rules with their scope and reason. Source: Fable 5.2 guide.

**Compaction.** The project-root CLAUDE.md is re-read from disk and re-injected after `/compact`; nested CLAUDE.md files and path-scoped rules load again on demand. Source: https://code.claude.com/docs/en/memory

**Placement heuristic from an applied guide.** In Anthropic's commerce-agent guide, content relevant to "a third or more of your traffic" belongs in the system prompt and the long tail in skills. Critical safety and legal rules always stay in the always-loaded prompt, but safety is enforced in the harness, not the prompt. Source: https://claude.com/blog/the-anatomy-of-effective-commerce-agents

### 2.4 (d) Orchestrator-to-subagent delegation and multi-agent coordination

**What a delegation prompt must contain.** From Anthropic's research system: each subagent "needs an objective, an output format, guidance on the tools and sources to use, and clear task boundaries." Vague tasks such as "research the semiconductor shortage" caused misread tasks, overlapping searches and no division of labor. Source: https://www.anthropic.com/engineering/multi-agent-research-system

**The subagent starts blind.** A non-fork subagent sees only the delegation message (plus CLAUDE.md where applicable). Restate critical rules in the prompt. A fork inherits the whole conversation and is cheaper when the task needs the same context, because it reuses the parent's prompt cache. Source: https://code.claude.com/docs/en/sub-agents

**Write the cost and the criteria into the delegation tool or rules.** Fable 5.2's guide says that if delegation is excessive, the subagent tool description should state what a subagent adds to session cost, when delegation is worth it and when not, and how to brief a subagent. A longer cost-focused description roughly halved the number of subagents at high effort. Review standing "delegate" lines in system prompts, skills and agent files first. Source: Fable 5.2 guide.

**Sample damping text from Anthropic.**

- General guide: use subagents when tasks can run in parallel, need isolated context, or are independent workstreams; work directly for simple tasks, sequential operations, single-file edits, or tasks that need context across steps. Source: prompting best practices.
- Opus 5 guide: delegate only for large, genuinely independent, parallelizable tasks; do not delegate work you can finish in a handful of tool calls; "do not use subagents to verify or double-check your own work"; prefer one subagent over several. Claude Code adds its own delegation instruction on Opus 5 only with the `claude_code` system prompt preset. Source: Opus 5 guide.

**Scale effort to complexity.** Put explicit effort rules in the orchestrator prompt: a simple fact-finding task needs one agent and a few tool calls; complex research may justify more than ten subagents with divided responsibilities. Without this, the research system spawned up to 50 subagents for simple queries. Source: multi-agent research post.

**Return format.** Each subagent returns a condensed summary, "often 1,000-2,000 tokens." For large outputs, have subagents write to the filesystem and pass back "lightweight references". Ask for short summaries so twenty results do not fill the parent's context. Source: context engineering post; multi-agent research post; https://code.claude.com/docs/en/best-practices

**Handoffs between agents.** For context resets or agent-to-agent handoffs, pass a structured artifact carrying the previous agent's state and next steps, preferably through files. Use sprint contracts: before work starts, the doer proposes what "done" means and how it will be verified, and the checker agrees. Use JSON for status that agents must not rewrite casually (the long-running-harness post found JSON less likely to be changed inappropriately than Markdown). Source: https://www.anthropic.com/engineering/harness-design-long-running-apps, https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents

**Specs for workers.** Constrain workers on the deliverables, not the path: spec errors cascade downstream, so keep specs high-level and "let them figure out the path." Give the complete task specification up front; Opus 5 performs best when given the full spec and left to run, and Sonnet 5's guide notes that underspecified prompts delivered over several turns reduce token efficiency and sometimes performance. Source: harness design post; Opus 5 guide; Sonnet 5 guide.

**Reviewers and verifiers.** A standalone evaluator tuned to be skeptical is "far more tractable" than making a generator critical of its own work. Out of the box, evaluators flagged real issues and then talked themselves into approving; calibrate with few-shot score breakdowns and require specific findings such as file and line references. An evaluator "is worth the cost when the task sits beyond what the current model does reliably solo." For code review, review prompts that say "only report high-severity issues" or "be conservative" lower recall on Opus 5 and Sonnet 5; if a separate filter stage exists, tell the finder its job is coverage and to report confidence and severity per finding. If filtering in one pass, give a concrete threshold rather than "important". Source: harness design post; Opus 5 guide; Sonnet 5 guide.

**Time and pacing.** Opus 5.5 is highly responsive to elapsed-time signals in multi-agent setups. A line such as `elapsed 340s / 1200s` appended to messages, or one sentence that says time matters, made agent teams finish sooner. The budget is advisory; keep a hard timeout. Source: Opus 5.5 guide.

**Unattended loops.** Treat a text-only end of turn as a report, not proof of completion. Keep the task's parts in a checklist the model updates. If items remain open with no blocker stated, send a short message naming them, and stop after two or three automatic continuations. If a background command or subagent is still running, wait for it before treating the task as done. Source: Opus 5.5 guide.

**Parallel calls.** The general guide gives a sample that asks for independent tool calls to run in parallel and dependent ones in sequence, with "Never use placeholders or guess missing parameters." The research system launched 3 to 5 subagents in parallel and cut research time by up to 90 percent on complex queries. Source: prompting best practices; multi-agent research post.

**Patterns and simplicity.** Start with the simplest solution and add complexity only when it improves outcomes. Orchestrator-workers fits when subtasks cannot be predicted in advance; evaluator-optimizer fits when evaluation criteria are clear. Show the agent's planning for transparency. Source: https://www.anthropic.com/engineering/building-effective-agents

**Removing scaffolding.** Harness components "encode assumptions about what Claude can't do on its own," and those assumptions go stale. Ask "what can I stop doing?" Context resets, sprint decomposition and per-sprint evaluation each became unnecessary on newer models in Anthropic's own harness. Remove one component at a time to see what is load-bearing. Source: https://claude.com/blog/harnessing-claudes-intelligence, harness design post.

### 2.5 (e) Tool descriptions and hook messages

**Tool descriptions.** "Provide extremely detailed descriptions. This is by far the most important factor in tool performance." Cover what the tool does, when to use it and when not to, what each parameter means and how it changes behavior, and caveats such as what the tool does not return. Aim for at least 3 to 4 sentences, more for complex tools. Use `input_examples` for complex or format-sensitive inputs (about 100 to 200 tokens each). Source: https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools

**Write as for a new hire.** Make implicit context explicit, including niche terms and relationships between resources. Use unambiguous parameter names (`user_id`, not `user`). Write descriptions like a docstring for a junior developer, with example usage, edge cases, input requirements and boundaries between similar tools. Source: https://www.anthropic.com/engineering/writing-tools-for-agents, https://www.anthropic.com/engineering/building-effective-agents

**Tool set design.** "More tools don't always lead to better outcomes." Give each tool a distinct purpose; if a human cannot say which tool to use, neither can an agent. Consolidate related operations (an `action` parameter, or a `schedule_event` tool rather than three calls). Namespace by service and resource (`github_list_prs`, `slack_send_message`). "Poka-yoke" the arguments so mistakes are hard: Anthropic fixed relative-path errors by requiring absolute paths. Source: define tools; writing tools post; building effective agents; context engineering post.

**Tool responses and errors.** Return high-signal, natural-language fields and stable identifiers; drop low-level fields such as `uuid` or `mime_type` unless needed. Paginate, filter or truncate large responses with sensible defaults, and when truncating, tell the agent how to search more efficiently. Write errors as specific, actionable instructions with an example of correct input, not opaque codes; the commerce guide's example is "Include a product ID when querying availability". Source: writing tools post; define tools; commerce agents guide.

**Iterate on descriptions with evaluations.** Small description changes can produce large gains; measure each change. In the research system, an agent that tested tools and rewrote their descriptions cut later task completion time by 40 percent. Source: writing tools post; multi-agent research post.

**Aggressive tool language.** Soften "CRITICAL: You MUST use this tool when..." to "Use this tool when...". Source: prompting best practices.

**Hook messages: which channel reaches Claude.** Source for this whole subsection: https://code.claude.com/docs/en/hooks

- Exit code 2: stderr becomes the blocking reason that Claude sees (on `PreToolUse`, as the tool error). On `PostToolUse`, where the tool already ran, exit 2 is still the way to get feedback to Claude.
- Exit 0: stderr is seen by neither Claude nor the user. Plain stdout is added as context on `UserPromptSubmit`, `UserPromptExpansion`, `SessionStart` and `PostModelSwitch`.
- `additionalContext`: wrapped in a system reminder and inserted where the hook fired. Claude reads it on the next request; it is not shown in the chat UI. Placement: start of conversation (`SessionStart`), alongside the prompt (`UserPromptSubmit`), next to the tool result (`PostToolUse`), end of turn so the conversation continues (`Stop`).
- `systemMessage`: shown to the user, not Claude. `reason` with `decision: "block"`: shown to Claude as the block explanation.
- Each string is capped at 10,000 characters. Beyond that Claude receives a file path and a 2,000-character preview, and is not asked to read the file, so keep anything Claude must see within the cap.

**Hook messages: wording.** "Write the text as factual statements rather than imperative system instructions." Statements such as "The deployment target is production" or "This repo uses `bun test`" read as project information. "Text framed as out-of-band system commands can trigger Claude's prompt-injection defenses, which causes Claude to surface the text to you instead of treating it as context." Use `additionalContext` for current state (branch, target, the test command for the edited file); keep static conventions in CLAUDE.md. Injected values such as timestamps and SHAs go stale on resume, except from `SessionStart`, which re-runs. The docs' block message example is short and states the reason and the alternative ("Blocked: Write operations not allowed. Use SELECT queries only."). Source: https://code.claude.com/docs/en/hooks, https://code.claude.com/docs/en/sub-agents

**Mid-session reminders in a harness.** Anthropic's Opus 5.5 and Fable 5.2 guides use one short, plain reminder ("The user hasn't heard from you in a while: say in a few words what you're doing, then continue."), appended and left in place, and capped at two or three repeats. The claude.com harness post recommends appending a system reminder in messages instead of editing the system prompt, and ordering prompts static first, dynamic last for caching. Source: Opus 5.5 and Fable 5.2 guides; harnessing Claude's intelligence.

**Untrusted content.** Mark pasted or third-party text with tags and tell the model to follow instructions inside only where the user's own message asks. The commerce guide fences third-party content as "material to report on, never to act on." Tags can be imitated, so this is one guardrail among several. Source: Opus 5.5 guide; commerce agents guide.

- **Unverified:** the hooks page section on prompt-based hooks (`type: "prompt"`) was beyond the part I could read, so I have no Anthropic guidance on wording those prompts beyond the `$ARGUMENTS` placeholder.

---

## 3. Anti-patterns Anthropic warns against

| Anti-pattern | What to do instead | Source |
|---|---|---|
| ALL CAPS, IMPORTANT, CRITICAL, "You MUST" as the default register | Plain wording; give the reason; a hook or deny rule for rules that cannot bend; a shorter file if lines get lost | Claude Code best practices; prompting best practices; skill-creator |
| Unscoped absolutes ("never retry", "never delete files") | Scoped rules with their reason ("ask before deleting files") and a list of steps that need no approval | Fable 5.2 guide |
| Over-prompting thoroughness: "If in doubt, use [tool]", "Default to [tool]", "don't be lazy", "keep going" | Targeted conditions ("use [tool] when it would improve your understanding"); a check to pass; effort setting | Prompting best practices; Claude Code best practices |
| "Think hard", "think step by step" as a thinking control; asking for written reasoning | Effort setting; ask for a short explanation or summary of actions | Claude Code best practices; Opus 5/5.5 and Fable 5.2 guides |
| "Answer directly without deliberating" on newer models | Lower effort | Fable 5.2 guide |
| Verification and double-check instructions on Opus 5 | Remove them; the model verifies on its own | Opus 5 guide |
| Standing "always delegate" lines; subagents to verify own work; delegating for a "better answer" | State when delegation pays (parallel, isolated, independent, large) and what it costs | Opus 5 and Fable 5.2 guides; Claude Code best practices |
| Vague subagent tasks with no output format or boundaries | Objective, output format, tool and source guidance, boundaries | Multi-agent research post |
| Vague skill or subagent descriptions ("Helps with documents") | What it does plus when to use it, with trigger terms, in third person | Skill authoring best practices |
| First- or second-person skill descriptions ("I can help...", "You can use this...") | Third person ("Processes Excel files...") | Skill authoring best practices |
| Bloated always-loaded context: long CLAUDE.md, architecture tours, long descriptions | Under 200 lines; only what Claude cannot see; path-scoped rules; skills; detail in the subagent body | Memory docs; Claude Code best practices; sub-agents docs |
| Explaining what Claude already knows | Assume Claude is smart; keep only content that justifies its tokens | Skill authoring best practices |
| Deeply nested skill references | One level deep from SKILL.md; table of contents for long files | Skill authoring best practices |
| Too many options | One default plus one escape hatch | Skill authoring best practices |
| Time-sensitive statements | An "old patterns" section | Skill authoring best practices |
| Inconsistent terminology | One term per concept | Skill authoring best practices |
| Contradictory instructions across files | Audit and remove; `/doctor prompt-audit` | Memory docs |
| Accumulated cautions in memory and notes | Delete stale cautions; restart stuck systems with trimmed memory | Fable 5.2 guide |
| Brittle if-else logic in prompts, or laundry lists of edge cases | Heuristics at the right altitude; a few canonical examples | Context engineering post |
| Negative-only format rules ("no markdown") | Describe the desired output; match prompt style to output style | Prompting best practices |
| Hard writing-style limits ("20 words or fewer") | Remove; use a clarity block aimed at the reader | Fable 5.2 guide |
| Review prompts that say "only high severity" or "be conservative" when coverage matters | Report everything with confidence and severity; filter in a separate stage | Opus 5 and Sonnet 5 guides |
| Imperative "system command" text in hook output | Factual statements of current state | Hooks docs |
| Prefilled assistant responses | Direct instructions, structured outputs, or tools (prefill returns 400 on 4.6 and later) | Prompting best practices |
| Overlapping or bloated tool sets; opaque errors | Distinct, consolidated, namespaced tools; actionable errors | Writing tools post; define tools |
| Keeping scaffolding written for older models | Retest each model; remove one component at a time | Harnessing Claude's intelligence; harness design post |
| Generic "avoid an AI look" design instructions | Name specific patterns to avoid, or give a concrete alternative | Opus 5.5 and Sonnet 5 guides |

**Conflict on prefill:** the claude.com prompting blog (Nov 2025) still lists prefill as a technique. The platform docs say prefill on the last assistant turn returns a 400 error from Claude 4.6 models onward. The docs are newer and authoritative for current models.

---

## 4. Checklists per artifact type

### 4.1 Subagent definition (`.claude/agents/*.md`)

- [ ] `name` and `description` are the only required fields; every other field name is spelled exactly (unknown fields are silently ignored).
- [ ] The description says what the agent does and when to use it, in one or two sentences, specific enough to route to this agent and no other.
- [ ] "Use proactively" appears only if testing shows the agent is undertriggered.
- [ ] Detail lives in the body, not the description; the combined description budget across agents stays well under 15,000 tokens.
- [ ] The body opens with a one-line role and the context that matters (for example "code you didn't write").
- [ ] The body says what to do when invoked (numbered steps if order matters), the criteria, what to skip, and the exact shape of the return (short summary, findings with file and line).
- [ ] The body stands alone: it does not rely on the main system prompt, output style or parent conversation.
- [ ] `tools` grants only what the job needs; read-only roles get no edit tools; `Agent` is omitted unless the agent should spawn others.
- [ ] Rules that cannot bend are enforced with tool limits or `PreToolUse` hooks, with prompt text as the first layer, not the only one.
- [ ] `model` fits the job (Haiku for simple collection jobs).
- [ ] No caps emphasis, no verification or "double-check" boilerplate, no instructions to write out reasoning.
- [ ] Absolute rules are scoped and give their reason.
- [ ] If `memory` is set, the body says when to read and update memory, and memory is pruned of stale cautions.
- [ ] Tested on the models it will run on.

### 4.2 Skill (`SKILL.md` plus files)

- [ ] `name`: lowercase letters, digits and hyphens, at most 64 characters, descriptive (gerund or noun phrase), no "claude" or "anthropic".
- [ ] `description`: third person; what it does plus when to use it; concrete trigger terms and phrasings; key use case first; within 1,024 characters (and the 1,536-character Claude Code listing cap with `when_to_use`).
- [ ] Inclusive about trigger contexts without loud emphasis; checked against should-trigger and near-miss should-not-trigger queries.
- [ ] Body under 500 lines; every paragraph justifies its tokens; no explanations of things Claude already knows.
- [ ] Guidance is written as standing instructions that hold for the whole task (Claude Code does not re-read the file); the most important content comes first.
- [ ] Degree of freedom matches fragility: heuristics for open tasks, exact commands for fragile ones.
- [ ] One default per decision, with one escape hatch.
- [ ] Reference files are linked directly from SKILL.md (one level deep), named descriptively, each with a "read this when..." line; long files have a table of contents.
- [ ] Scripts: it is explicit whether to run or read them; they handle errors themselves and print actionable messages; constants are justified.
- [ ] Consistent terminology; no time-sensitive statements; forward-slash paths; fully qualified MCP tool names.
- [ ] Short reasons where they change how a rule generalizes; no caps emphasis.
- [ ] Side-effecting workflows use `disable-model-invocation: true`; background knowledge uses `user-invocable: false`; `context: fork` only with an explicit task.
- [ ] Portable fields only, if the skill will also be uploaded to claude.ai or the API.
- [ ] Evaluated: baseline without the skill, at least three scenarios, fresh-session tests, every target model.

### 4.3 Rules file or CLAUDE.md

- [ ] Under 200 lines per file; the total across always-loaded files is checked as well.
- [ ] Every line passes the test "would Claude make a mistake without this?"; nothing Claude can read from the repo.
- [ ] Contents: commands to verify work, misleading spots in the code, decisions not in the repo, repeated corrections.
- [ ] Each instruction is concrete and checkable ("Run `X` before committing").
- [ ] Grouped under headers and bullets.
- [ ] Rules for part of the codebase use `paths:` frontmatter; procedures are moved to skills.
- [ ] No contradictions with other CLAUDE.md files, rules or user-level rules; `/doctor prompt-audit` run after edits.
- [ ] No caps emphasis; a line that keeps being missed is moved to a hook or deny rule, or the file is shortened.
- [ ] Absolute rules are scoped with their reason; routine steps that need no approval are named.
- [ ] No instructions written for older models (anti-laziness, forced status updates, "think hard", "if in doubt use the tool", standing delegation or verification orders).
- [ ] Hooks that only enforce preferences are removed.

### 4.4 Delegation prompt (orchestrator to subagent)

- [ ] Delegation is warranted: parallel, isolated or independent, and larger than a handful of tool calls; not to verify the orchestrator's own work and not for a "better answer".
- [ ] Self-contained: the subagent has not seen the conversation, so the prompt carries the relevant facts, paths and the user's exact words where they matter.
- [ ] States the objective and what "done" means, ideally with a check to run.
- [ ] States task boundaries: in scope, out of scope, and which files or areas belong to another worker.
- [ ] Gives guidance on tools and sources, and names the existing helpers to reuse.
- [ ] Restates critical rules rather than assuming the subagent knows them.
- [ ] Specifies the output format and size (a condensed summary, often 1,000 to 2,000 tokens; large artifacts written to files and returned as paths).
- [ ] For reviewers: skeptical stance, concrete reporting threshold or "report everything with confidence and severity", findings with file and line.
- [ ] Effort is scaled to the task; spawn counts are low; one subagent where one suffices.
- [ ] Plain register: no caps, no "think hard", no request to write out reasoning.
- [ ] Approvals and absolute rules are specific and scoped.

### 4.5 Tool descriptions and hook messages (supplementary)

- [ ] Tool description: what, when, when not, each parameter's meaning, caveats; at least 3 to 4 sentences; unambiguous parameter names; examples for complex inputs; namespaced name; no "CRITICAL/MUST".
- [ ] Tool errors: specific, actionable, with an example of correct input.
- [ ] Hook output: the right channel (exit 2 stderr or `reason` for blocks, `additionalContext` for context, `systemMessage` for the user); under 10,000 characters per string.
- [ ] Hook text: factual statements of current state, not imperative system commands; short; states the reason and the alternative when blocking.
- [ ] Static conventions live in CLAUDE.md, not in hooks.

---

## 5. Sources

All sources were accessed on 2026-12-05. "Pub." is the publication or entry date where the source states one.

**Anthropic platform docs (platform.claude.com)**

1. Prompting best practices. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices
2. Prompting Claude Fable 5.2. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-fable-5-2
3. Prompting Claude Opus 5. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5
4. Prompting Claude Opus 5.5. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-opus-5-5
5. Prompting Claude Sonnet 5. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5
6. Prompt engineering overview. https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/overview
7. Skill authoring best practices. https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
8. Agent Skills overview. https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview
9. Define tools. https://platform.claude.com/docs/en/agents-and-tools/tool-use/define-tools
10. System prompts release notes, index. https://platform.claude.com/docs/en/release-notes/system-prompts (served as .../system-prompts/overview)
11. Claude Opus 5.5 system prompts (entries of Sep 22, Oct 27 and Nov 9, 2026). https://platform.claude.com/docs/en/release-notes/system-prompts/claude-opus-5-5

**Claude Code docs (code.claude.com)**

12. Create custom subagents. https://code.claude.com/docs/en/sub-agents
13. Extend Claude with skills. https://code.claude.com/docs/en/skills
14. How Claude remembers your project (memory, CLAUDE.md, rules). https://code.claude.com/docs/en/memory
15. Best practices for Claude Code. https://code.claude.com/docs/en/best-practices (the old URL https://www.anthropic.com/engineering/claude-code-best-practices now redirects here with a 308)
16. Hooks reference. https://code.claude.com/docs/en/hooks (read partially; see gaps)
17. Output styles. https://code.claude.com/docs/en/output-styles

**Anthropic engineering blog (anthropic.com/engineering)**

18. Building effective agents. Pub. Dec 19, 2024. https://www.anthropic.com/engineering/building-effective-agents
19. How we built our multi-agent research system. Pub. Jun 13, 2025. https://www.anthropic.com/engineering/multi-agent-research-system
20. Writing effective tools for AI agents, with agents. Pub. Sep 11, 2025. https://www.anthropic.com/engineering/writing-tools-for-agents
21. Effective context engineering for AI agents. Pub. Sep 29, 2025. https://www.anthropic.com/engineering/effective-context-engineering-for-ai-agents
22. Equipping agents for the real world with Agent Skills. Pub. Oct 16, 2025. https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills
23. Effective harnesses for long-running agents. Pub. Nov 26, 2025. https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents
24. Harness design for long-running apps. Pub. Mar 24, 2026. https://www.anthropic.com/engineering/harness-design-long-running-apps

**claude.com blog**

25. Best practices for prompt engineering. Pub. Nov 10, 2025. https://claude.com/blog/best-practices-for-prompt-engineering
26. Agent harness design: 3 patterns for harnessing Claude's intelligence. Pub. Apr 2, 2026. https://claude.com/blog/harnessing-claudes-intelligence
27. A guide to the anatomy of effective commerce agents. Pub. Sep 2, 2026. https://claude.com/blog/the-anatomy-of-effective-commerce-agents

**anthropics GitHub**

28. skill-creator SKILL.md (anthropics/skills, main branch). https://raw.githubusercontent.com/anthropics/skills/main/skills/skill-creator/SKILL.md

### Gaps and limits

- The hooks reference is about 300,000 characters; I read the first third. The guidance on prompt-based hooks (`type: "prompt"`) and some per-event decision fields was not covered.
- Model-specific prompting pages for Fable 5.1, Fable 5, Sonnet 5.5, Haiku 5.5 and Opus 4.8 were not fetched. Their summaries in source 1 were used where cited. Advice for Haiku-run subagents in particular may need a check against the Haiku 5.5 page.
- Claude Code's own system prompt is not published by Anthropic in the docs I found, so it is not analyzed here.
- The engineering posts "Demystifying evals for AI agents" (January 2026), "Scaling Managed Agents" and "How we contain Claude" appeared in search results but were not read.
- The analysis of how Anthropic writes its published system prompt (section 2.0) is my own observation from one model's three entries, not a stated Anthropic rule.
